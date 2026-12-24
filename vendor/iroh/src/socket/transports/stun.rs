/*!
 * 从承载 QUIC 的 IPv4 端口发送 STUN 查询（RFC 8489），核对并解析应答
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use std::{
    collections::HashMap,
    io,
    net::{Ipv4Addr, SocketAddr, SocketAddrV4},
    sync::{
        Arc, Mutex, Weak,
        atomic::{AtomicUsize, Ordering},
    },
};

use n0_future::time::{self, Duration};
use netwatch::UdpSocket;
use tokio::sync::oneshot;

const COOKIE: u32 = 0x2112_A442;
const HEADER_LEN: usize = 20;
const BINDING_REQUEST: u16 = 0x0001;
const BINDING_SUCCESS: u16 = 0x0101;
const XOR_MAPPED_ADDRESS: u16 = 0x0020;
const FAMILY_IPV4: u8 = 1;
/// 没有应答时隔这么久重发一次。
const RESEND_AFTER: Duration = Duration::from_millis(500);

type TxId = [u8; 12];

/// 一个端口上等待应答的查询。
#[derive(Debug, Default)]
pub(crate) struct Pending {
    /// 等待中的数量，为 0 时收包只多一次读取。
    count: AtomicUsize,
    waiting: Mutex<HashMap<TxId, (SocketAddrV4, oneshot::Sender<SocketAddrV4>)>>,
}

impl Pending {
    fn add(
        &self,
        id: TxId,
        server: SocketAddrV4,
    ) -> (Waiting<'_>, oneshot::Receiver<SocketAddrV4>) {
        let (tx, rx) = oneshot::channel();
        let mut waiting = self.waiting.lock().expect("poisoned");
        waiting.insert(id, (server, tx));
        self.count.store(waiting.len(), Ordering::Release);
        (Waiting { pending: self, id }, rx)
    }

    fn remove(&self, id: &TxId) -> Option<oneshot::Sender<SocketAddrV4>> {
        let mut waiting = self.waiting.lock().expect("poisoned");
        let sender = waiting.remove(id).map(|(_, sender)| sender);
        self.count.store(waiting.len(), Ordering::Release);
        sender
    }

    /// 把应答交给对应的查询。应答的固定位是 0，QUIC 会自己忽略，不用从收包里删除。
    pub(super) fn receive(&self, from: SocketAddr, datagram: &[u8]) {
        if self.count.load(Ordering::Acquire) == 0 {
            return;
        }
        let Some((id, mapped)) = parse_answer(datagram) else {
            return;
        };
        let asked = self
            .waiting
            .lock()
            .expect("poisoned")
            .get(&id)
            .map(|(server, _)| *server);
        if asked.map(SocketAddr::V4) != Some(from) {
            return;
        }
        if let Some(sender) = self.remove(&id) {
            sender.send(mapped).ok();
        }
    }
}

/// 调用方放弃时删除对应的查询。
struct Waiting<'a> {
    pending: &'a Pending,
    id: TxId,
}

impl Drop for Waiting<'_> {
    fn drop(&mut self) {
        self.pending.remove(&self.id);
    }
}

/// 发送查询的端口。只保留弱引用，连接关闭后端口要能立即释放。
#[derive(Debug, Clone)]
pub(crate) struct StunSocket {
    pub(super) socket: Weak<UdpSocket>,
    pub(super) pending: Arc<Pending>,
}

impl StunSocket {
    /// 向 `server` 查询这个端口的公网地址，没有应答就重发，时限由调用方控制。
    pub(crate) async fn binding(&self, server: SocketAddrV4) -> io::Result<SocketAddrV4> {
        let id: TxId = rand::random();
        let request = binding_request(&id);
        let (_waiting, mut answer) = self.pending.add(id, server);
        loop {
            let socket = self.socket.upgrade().ok_or(io::ErrorKind::NotConnected)?;
            let sent = socket.try_send_noq(&noq_udp::Transmit {
                destination: server.into(),
                ecn: None,
                contents: &request,
                segment_size: None,
                src_ip: super::source::pick(server.into(), None),
            });
            drop(socket);
            if let Err(err) = sent
                && err.kind() != io::ErrorKind::WouldBlock
            {
                return Err(err);
            }
            if let Ok(mapped) = time::timeout(RESEND_AFTER, &mut answer).await {
                return mapped.map_err(|_| io::ErrorKind::ConnectionAborted.into());
            }
        }
    }
}

fn binding_request(id: &TxId) -> [u8; HEADER_LEN] {
    let mut out = [0; HEADER_LEN];
    out[..2].copy_from_slice(&BINDING_REQUEST.to_be_bytes());
    out[4..8].copy_from_slice(&COOKIE.to_be_bytes());
    out[8..].copy_from_slice(id);
    out
}

/// 解析成功应答里的事务号和公网地址。
fn parse_answer(data: &[u8]) -> Option<(TxId, SocketAddrV4)> {
    let u16_at =
        |data: &[u8], at: usize| Some(u16::from_be_bytes(data.get(at..at + 2)?.try_into().ok()?));
    if u16_at(data, 0)? != BINDING_SUCCESS || data.get(4..8)? != COOKIE.to_be_bytes() {
        return None;
    }
    let id: TxId = data.get(8..HEADER_LEN)?.try_into().ok()?;
    let mut rest = data.get(HEADER_LEN..HEADER_LEN + usize::from(u16_at(data, 2)?))?;
    while !rest.is_empty() {
        let len = usize::from(u16_at(rest, 2)?);
        let value = rest.get(4..4 + len)?;
        if u16_at(rest, 0)? == XOR_MAPPED_ADDRESS && len == 8 && value[1] == FAMILY_IPV4 {
            let port = u16_at(value, 2)? ^ (COOKIE >> 16) as u16;
            let ip = u32::from_be_bytes(value[4..].try_into().ok()?) ^ COOKIE;
            return Some((id, SocketAddrV4::new(Ipv4Addr::from(ip), port)));
        }
        // 每个属性按 4 字节对齐
        rest = rest.get(4 + len.next_multiple_of(4)..)?;
    }
    None
}

#[cfg(test)]
mod tests {
    use super::*;

    const SERVER: SocketAddrV4 = SocketAddrV4::new(Ipv4Addr::new(192, 0, 2, 1), 3478);

    fn answer(id: &TxId, mapped: SocketAddrV4) -> Vec<u8> {
        // 先放一个长 5 字节、补齐到 8 字节的 SOFTWARE 属性
        let mut out = vec![1, 1, 0, 24];
        out.extend(COOKIE.to_be_bytes());
        out.extend(id);
        out.extend([0x80, 0x22, 0, 5, b'h', b'e', b'l', b'l', b'o', 0, 0, 0]);
        out.extend([0, 0x20, 0, 8, 0, FAMILY_IPV4]);
        out.extend((mapped.port() ^ 0x2112).to_be_bytes());
        out.extend((u32::from(*mapped.ip()) ^ COOKIE).to_be_bytes());
        out
    }

    /// RFC 5769 第 2.2 节的 IPv4 应答样例。
    #[test]
    fn reads_the_rfc_test_vector() {
        let data = b"\x01\x01\x00\x3c\x21\x12\xa4\x42\xb7\xe7\xa7\x01\xbc\x34\xd6\x86\xfa\x87\xdf\xae\
            \x80\x22\x00\x0b\x74\x65\x73\x74\x20\x76\x65\x63\x74\x6f\x72\x20\
            \x00\x20\x00\x08\x00\x01\xa1\x47\xe1\x12\xa6\x43\
            \x00\x08\x00\x14\x2b\x91\xf5\x99\xfd\x9e\x90\xc3\x8c\x74\x89\xf9\x2a\xf9\xba\x53\xf0\x6b\xe7\xd7\
            \x80\x28\x00\x04\xc0\x7d\x4c\x96";
        let (id, mapped) = parse_answer(data).unwrap();
        assert_eq!(id, data[8..20]);
        assert_eq!(mapped, "192.0.2.1:32853".parse().unwrap());
    }

    #[test]
    fn malformed_answers_are_ignored() {
        let good = answer(&[7; 12], "203.0.113.5:4000".parse().unwrap());
        assert!(parse_answer(&good).is_some());
        for len in 0..good.len() {
            assert_eq!(parse_answer(&good[..len]), None, "截到 {len} 字节");
        }
        for (at, value) in [
            (0, 0x40),
            (1, 0x11),
            (4, 0),
            (3, 255),
            (23, 255),
            (35, 4),
            (37, 2),
        ] {
            let mut bad = good.clone();
            bad[at] = value;
            assert_eq!(parse_answer(&bad), None, "第 {at} 字节");
        }
    }

    #[tokio::test]
    async fn only_the_asked_server_can_answer() {
        let pending = Pending::default();
        let mapped = "203.0.113.5:4000".parse().unwrap();
        let (waiting, mut rx) = pending.add([7; 12], SERVER);
        pending.receive("192.0.2.9:3478".parse().unwrap(), &answer(&[7; 12], mapped));
        pending.receive(SERVER.into(), &answer(&[8; 12], mapped));
        assert!(rx.try_recv().is_err());
        pending.receive(SERVER.into(), &answer(&[7; 12], mapped));
        assert_eq!(rx.await.unwrap(), mapped);
        drop(waiting);

        let (waiting, _rx) = pending.add([9; 12], SERVER);
        drop(waiting);
        assert_eq!(pending.count.load(Ordering::Acquire), 0, "放弃的查询要删除");
    }
}
