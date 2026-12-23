/*!
 * 把发往指定设备的 IPv4 数据报交给本机的隧道程序，并还原它转来的数据报
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    collections::HashSet,
    io,
    net::{IpAddr, Ipv4Addr, SocketAddr, SocketAddrV4},
    sync::{
        Arc, RwLock, Weak,
        atomic::{AtomicBool, Ordering},
    },
};

use n0_future::time::{self, Duration};
use netwatch::UdpSocket;
use tokio::sync::watch;

/// 每个数据报开头是对方地址：4 字节 IPv4 地址和 2 字节端口，全为 0 时表示登记。
const ADDR_LEN: usize = 6;
/// 没有应答时隔这么久重发一次登记。
const RESEND_AFTER: Duration = Duration::from_millis(300);

/// 登记时出示的令牌。
pub type TunnelToken = [u8; 16];

/// 隧道程序的应答：本机在隧道里的地址，和经隧道能到达的设备。
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct TunnelNetwork {
    /// 本机在隧道里的地址，隧道还没有连上时为空。
    pub local_addr: Option<SocketAddrV4>,
    /// 经隧道能到达的设备地址。
    pub peers: HashSet<Ipv4Addr>,
}

#[derive(Debug)]
struct Route {
    program: SocketAddrV4,
    network: TunnelNetwork,
}

/// 一个端口使用的隧道。
#[derive(Debug)]
pub(crate) struct Tunnel {
    /// 没有使用隧道时，每次收发只多一次读取。
    is_active: AtomicBool,
    route: RwLock<Option<Route>>,
    answers: watch::Sender<u64>,
}

impl Default for Tunnel {
    fn default() -> Self {
        Self {
            is_active: AtomicBool::new(false),
            route: RwLock::new(None),
            answers: watch::Sender::new(0),
        }
    }
}

/// 交给隧道程序的数据。
pub(super) struct Wrapped {
    pub(super) program: SocketAddr,
    pub(super) contents: Vec<u8>,
    pub(super) segment_size: Option<usize>,
}

impl Tunnel {
    /// 目标不经过隧道时返回空。`src` 是对方上次发到的本机地址，必须用同一个地址回复。
    pub(super) fn wrap(
        &self,
        dst: SocketAddr,
        src: Option<IpAddr>,
        contents: &[u8],
        segment_size: Option<usize>,
    ) -> Option<Wrapped> {
        if !self.is_active.load(Ordering::Acquire) {
            return None;
        }
        let SocketAddr::V4(dst) = dst else {
            return None;
        };
        let route = self.route.read().expect("poisoned");
        let Route { program, network } = route.as_ref()?;
        let local = IpAddr::V4(*network.local_addr?.ip());
        if !network.peers.contains(dst.ip()) || src.is_some_and(|src| src != local) {
            return None;
        }
        let segment = segment_size.unwrap_or(contents.len()).max(1);
        let count = contents.len().div_ceil(segment);
        let mut out = Vec::with_capacity(contents.len() + count * ADDR_LEN);
        for datagram in contents.chunks(segment) {
            out.extend(dst.ip().octets());
            out.extend(dst.port().to_be_bytes());
            out.extend(datagram);
        }
        Some(Wrapped {
            program: SocketAddr::V4(*program),
            contents: out,
            segment_size: segment_size.map(|size| size + ADDR_LEN),
        })
    }

    /// 还原隧道程序转来的数据报，来自其他地址的不改动。
    pub(super) fn unwrap(&self, meta: &mut noq_udp::RecvMeta, data: &mut [u8]) {
        if !self.is_active.load(Ordering::Acquire) {
            return;
        }
        let local = {
            let route = self.route.read().expect("poisoned");
            match route.as_ref() {
                Some(route) if is_same_addr(meta.addr, route.program) => route.network.local_addr,
                _ => return,
            }
        };
        let (total, stride) = (meta.len.min(data.len()), meta.stride);
        let (mut read, mut written) = (0, 0);
        let mut peer = None;
        while stride > ADDR_LEN && read < total {
            let end = (read + stride).min(total);
            let datagram = &data[read..end];
            let from = datagram.get(..ADDR_LEN).map(read_addr);
            match from {
                Some(addr) if addr.port() == 0 => self.receive_answer(&datagram[ADDR_LEN..]),
                // 系统合并成一批的数据报只能有一个来源，另一个设备的由 QUIC 重发
                Some(addr) if *peer.get_or_insert(addr) == addr => {
                    data.copy_within(read + ADDR_LEN..end, written);
                    written += end - read - ADDR_LEN;
                }
                _ => {}
            }
            read = end;
        }
        meta.len = written;
        meta.stride = stride.saturating_sub(ADDR_LEN);
        if let Some(peer) = peer {
            meta.addr = SocketAddr::V4(peer);
            meta.dst_ip = local.map(|addr| IpAddr::V4(*addr.ip()));
        }
    }

    fn receive_answer(&self, content: &[u8]) {
        let network = parse_answer(content);
        if let Some(route) = self.route.write().expect("poisoned").as_mut() {
            route.network = network;
        }
        self.answers.send_modify(|count| *count += 1);
    }

    fn set_program(&self, program: SocketAddrV4) {
        let mut route = self.route.write().expect("poisoned");
        if route.as_ref().is_none_or(|route| route.program != program) {
            *route = Some(Route {
                program,
                network: TunnelNetwork::default(),
            });
        }
        self.is_active.store(true, Ordering::Release);
    }

    fn network(&self) -> TunnelNetwork {
        let route = self.route.read().expect("poisoned");
        route
            .as_ref()
            .map(|route| route.network.clone())
            .unwrap_or_default()
    }

    fn clear(&self) {
        self.is_active.store(false, Ordering::Release);
        *self.route.write().expect("poisoned") = None;
    }
}

/// 收发登记的端口。只保留弱引用，连接关闭后端口要能立即释放。
#[derive(Debug, Clone)]
pub(crate) struct TunnelSocket {
    pub(super) socket: Weak<UdpSocket>,
    pub(super) tunnel: Arc<Tunnel>,
}

impl TunnelSocket {
    /// 向隧道程序登记并返回它的应答，没有应答就重发，时限由调用方控制。
    pub(crate) async fn join(
        &self,
        program: SocketAddrV4,
        token: &TunnelToken,
    ) -> io::Result<TunnelNetwork> {
        let mut answers = self.tunnel.answers.subscribe();
        self.tunnel.set_program(program);
        let request = [&[0; ADDR_LEN][..], token].concat();
        loop {
            let socket = self.socket.upgrade().ok_or(io::ErrorKind::NotConnected)?;
            let sent = socket.try_send_noq(&noq_udp::Transmit {
                destination: program.into(),
                ecn: None,
                contents: &request,
                segment_size: None,
                src_ip: None,
            });
            drop(socket);
            if let Err(err) = sent
                && err.kind() != io::ErrorKind::WouldBlock
            {
                return Err(err);
            }
            if let Ok(changed) = time::timeout(RESEND_AFTER, answers.changed()).await {
                changed.map_err(|_| io::ErrorKind::ConnectionAborted)?;
                return Ok(self.tunnel.network());
            }
        }
    }

    /// 不再使用隧道。
    pub(crate) fn leave(&self) {
        self.tunnel.clear();
    }
}

fn is_same_addr(addr: SocketAddr, program: SocketAddrV4) -> bool {
    addr.port() == program.port() && addr.ip().to_canonical() == IpAddr::V4(*program.ip())
}

/// `data` 至少有 [`ADDR_LEN`] 字节。
fn read_addr(data: &[u8]) -> SocketAddrV4 {
    let ip = Ipv4Addr::new(data[0], data[1], data[2], data[3]);
    SocketAddrV4::new(ip, u16::from_be_bytes([data[4], data[5]]))
}

/// 应答依次为本机地址和端口、每台设备的 4 字节地址，隧道没有连上时为空。
fn parse_answer(content: &[u8]) -> TunnelNetwork {
    let Some((local, peers)) = content.split_at_checked(ADDR_LEN) else {
        return TunnelNetwork::default();
    };
    let mut network = TunnelNetwork {
        local_addr: Some(read_addr(local)),
        peers: HashSet::new(),
    };
    for octets in peers.chunks_exact(4) {
        network
            .peers
            .insert(Ipv4Addr::new(octets[0], octets[1], octets[2], octets[3]));
    }
    network
}

#[cfg(test)]
mod tests {
    use super::*;

    const PROGRAM: SocketAddrV4 = SocketAddrV4::new(Ipv4Addr::LOCALHOST, 5000);
    const LOCAL: SocketAddrV4 = SocketAddrV4::new(Ipv4Addr::new(100, 64, 0, 1), 47820);
    const PEER: SocketAddrV4 = SocketAddrV4::new(Ipv4Addr::new(100, 64, 0, 2), 50000);
    const OTHER: SocketAddrV4 = SocketAddrV4::new(Ipv4Addr::new(100, 64, 0, 3), 50000);

    fn frame(addr: SocketAddrV4, content: &[u8]) -> Vec<u8> {
        let mut out = addr.ip().octets().to_vec();
        out.extend(addr.port().to_be_bytes());
        out.extend(content);
        out
    }

    fn answer() -> Vec<u8> {
        let mut content = frame(LOCAL, &PEER.ip().octets());
        content.extend(OTHER.ip().octets());
        frame(SocketAddrV4::new(Ipv4Addr::UNSPECIFIED, 0), &content)
    }

    fn meta(from: SocketAddr, len: usize, stride: usize) -> noq_udp::RecvMeta {
        let mut meta = noq_udp::RecvMeta::default();
        meta.addr = from;
        meta.len = len;
        meta.stride = stride;
        meta
    }

    fn joined() -> Tunnel {
        let tunnel = Tunnel::default();
        tunnel.set_program(PROGRAM);
        let mut data = answer();
        let mut meta = meta(PROGRAM.into(), data.len(), data.len());
        tunnel.unwrap(&mut meta, &mut data);
        assert_eq!(meta.len, 0, "登记应答不交给 QUIC");
        tunnel
    }

    #[test]
    fn answer_lists_the_local_address_and_peers() {
        let network = joined().network();
        assert_eq!(network.local_addr, Some(LOCAL));
        assert_eq!(network.peers, HashSet::from([*PEER.ip(), *OTHER.ip()]));
        assert_eq!(parse_answer(&[]), TunnelNetwork::default());
    }

    #[test]
    fn every_segment_gets_the_peer_address() {
        let wrapped = joined().wrap(PEER.into(), None, b"aaaabbbbcc", Some(4)).unwrap();
        assert_eq!(wrapped.program, SocketAddr::V4(PROGRAM));
        assert_eq!(wrapped.segment_size, Some(10));
        let expected = [frame(PEER, b"aaaa"), frame(PEER, b"bbbb"), frame(PEER, b"cc")].concat();
        assert_eq!(wrapped.contents, expected);
    }

    #[test]
    fn only_known_peers_use_the_tunnel() {
        let tunnel = joined();
        let is_wrapped = |dst: &str, src: Option<IpAddr>| {
            tunnel.wrap(dst.parse().unwrap(), src, b"data", None).is_some()
        };
        assert!(is_wrapped("100.64.0.2:50000", None));
        assert!(is_wrapped("100.64.0.2:50000", Some((*LOCAL.ip()).into())));
        assert!(!is_wrapped("100.64.0.2:50000", Some([100, 64, 0, 9].into())), "从另一个网卡收到的从原网卡回复");
        assert!(!is_wrapped("100.64.0.4:50000", None));
        assert!(!is_wrapped("192.168.1.2:50000", None));
        assert!(!is_wrapped("[fd7a:115c:a1e0::2]:50000", None));
        tunnel.clear();
        assert!(!is_wrapped("100.64.0.2:50000", None));
    }

    #[test]
    fn received_batch_is_restored_in_place() {
        let tunnel = joined();
        let mut data = [frame(PEER, b"aaaa"), frame(OTHER, b"xxxx"), frame(PEER, b"bbbb"), frame(PEER, b"cc")].concat();
        // IPv6 端口收到的 IPv4 数据报，来源是映射地址
        let from = SocketAddr::new(PROGRAM.ip().to_ipv6_mapped().into(), PROGRAM.port());
        let mut meta = meta(from, data.len(), 10);
        tunnel.unwrap(&mut meta, &mut data);
        assert_eq!(&data[..meta.len], b"aaaabbbbcc");
        assert_eq!(meta.stride, 4);
        assert_eq!(meta.addr, SocketAddr::V4(PEER));
        assert_eq!(meta.dst_ip, Some((*LOCAL.ip()).into()));
    }

    #[test]
    fn other_senders_are_untouched() {
        let tunnel = joined();
        let mut data = frame(PEER, b"data");
        let from: SocketAddr = "127.0.0.1:5001".parse().unwrap();
        let mut meta = meta(from, data.len(), data.len());
        tunnel.unwrap(&mut meta, &mut data);
        assert_eq!((meta.addr, meta.len), (from, 10));
        assert_eq!(data, frame(PEER, b"data"));
    }

    #[test]
    fn malformed_datagrams_are_dropped() {
        let tunnel = joined();
        for len in 0..=ADDR_LEN {
            let mut data = vec![1; len];
            let mut meta = meta(PROGRAM.into(), len, len);
            tunnel.unwrap(&mut meta, &mut data);
            assert_eq!(meta.len, 0, "{len} 字节");
        }
    }
}
