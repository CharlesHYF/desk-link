/*!
 * 让网络端点经本机的隧道程序收发数据，并对外告知它在隧道里的地址
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    collections::{BTreeSet, HashSet},
    fmt,
    net::{IpAddr, Ipv4Addr, SocketAddr, SocketAddrV4},
    str::FromStr,
    sync::{PoisonError, RwLock},
    time::Duration,
};

use iroh::{Endpoint, endpoint::TunnelToken};
use tokio::{
    sync::oneshot,
    time::{sleep, timeout},
};

/// 登记的间隔，必须小于隧道程序停止转发的时限 20 秒。
const JOIN_INTERVAL: Duration = Duration::from_secs(5);

/// 隧道还不能用时重试得更勤，连上后尽快可用。
const RETRY_INTERVAL: Duration = Duration::from_secs(1);

/// 等待应答的上限。
const ANSWER_LIMIT: Duration = Duration::from_secs(2);

/// 连续这么多次没有应答就换一份凭据，隧道程序可能已经重新启动。
const MAX_FAILURES: u32 = 3;

/// 使用隧道程序的凭据，文字形式是 `127.0.0.1:端口/十六进制令牌`。
#[derive(Clone, Copy, PartialEq, Eq)]
pub struct Ticket {
    pub program: SocketAddrV4,
    pub token: TunnelToken,
}

impl Ticket {
    /// 令牌的十六进制文字。
    pub fn token_text(&self) -> String {
        self.token.iter().map(|byte| format!("{byte:02x}")).collect()
    }
}

impl fmt::Display for Ticket {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}/{}", self.program, self.token_text())
    }
}

impl fmt::Debug for Ticket {
    /// 日志里不写令牌。
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "Ticket({})", self.program)
    }
}

impl FromStr for Ticket {
    type Err = InvalidTicket;

    fn from_str(text: &str) -> Result<Self, InvalidTicket> {
        let (program, digits) = text.split_once('/').ok_or(InvalidTicket)?;
        let program: SocketAddrV4 = program.parse().map_err(|_| InvalidTicket)?;
        if *program.ip() != Ipv4Addr::LOCALHOST || digits.len() != 32 || !digits.is_ascii() {
            return Err(InvalidTicket);
        }
        let mut token = TunnelToken::default();
        for (index, byte) in token.iter_mut().enumerate() {
            let pair = &digits[index * 2..index * 2 + 2];
            *byte = u8::from_str_radix(pair, 16).map_err(|_| InvalidTicket)?;
        }
        Ok(Self { program, token })
    }
}

/// 凭据的文字格式不对，或者不是本机地址。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct InvalidTicket;

impl fmt::Display for InvalidTicket {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("invalid tunnel ticket")
    }
}

impl std::error::Error for InvalidTicket {}

/// 一次登记的结果。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Joined {
    /// 可以经隧道收发数据。
    Connected,
    /// 隧道程序在运行，但还没有登录或没有连上网络。
    Waiting,
    /// 隧道程序没有应答，凭据可能已经失效。
    NoAnswer,
}

/// 端点使用隧道期间持有它，丢弃后停止使用。
struct Membership {
    ep: Endpoint,
    announced: Option<SocketAddrV4>,
}

impl Membership {
    /// 登记一次，并更新对外告知的地址。
    async fn renew(&mut self, ticket: &Ticket) -> Joined {
        let request = self.ep.join_tunnel(ticket.program, &ticket.token);
        let Ok(Ok(network)) = timeout(ANSWER_LIMIT, request).await else {
            return Joined::NoAnswer;
        };
        remember_peers(&network.peers);
        self.announce(network.local_addr).await;
        match network.local_addr {
            Some(_) => Joined::Connected,
            None => Joined::Waiting,
        }
    }

    /// 停止使用隧道并撤回地址。
    async fn leave(&mut self) {
        self.ep.leave_tunnel();
        self.announce(None).await;
    }

    async fn announce(&mut self, addr: Option<SocketAddrV4>) {
        if self.announced == addr {
            return;
        }
        tracing::info!(?addr, "address in the tunnel");
        if let Some(old) = self.announced.take() {
            self.ep.remove_external_addr(&SocketAddr::V4(old)).await;
        }
        if let Some(new) = addr {
            self.ep.add_external_addr(SocketAddr::V4(new)).await;
        }
        self.announced = addr;
    }
}

impl Drop for Membership {
    fn drop(&mut self) {
        self.ep.leave_tunnel();
    }
}

/// 隧道里全部设备的地址，供判断线路类型使用。
static PEERS: RwLock<BTreeSet<Ipv4Addr>> = RwLock::new(BTreeSet::new());

fn remember_peers(peers: &HashSet<Ipv4Addr>) {
    let peers = BTreeSet::from_iter(peers.iter().copied());
    let is_changed = *PEERS.read().unwrap_or_else(PoisonError::into_inner) != peers;
    if is_changed {
        *PEERS.write().unwrap_or_else(PoisonError::into_inner) = peers;
    }
}

/// `ip` 是不是隧道里的设备，发给它的数据不经过系统网卡。
pub fn is_peer(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(ip) => PEERS.read().unwrap_or_else(PoisonError::into_inner).contains(&ip),
        IpAddr::V6(_) => false,
    }
}

/// 持续使用隧道，直到端点关闭。`get_ticket` 给出当前的凭据，返回空表示不使用隧道。
///
/// 第一次尝试有结果后触发 `ready`。
pub async fn keep_joined<T: Future<Output = Option<Ticket>>>(
    ep: Endpoint,
    get_ticket: impl Fn() -> T,
    ready: oneshot::Sender<()>,
) {
    let mut membership = Membership { ep: ep.clone(), announced: None };
    let mut ready = Some(ready);
    let work = async {
        let mut ticket = None;
        let mut failures = 0;
        loop {
            if ticket.is_none() {
                ticket = get_ticket().await;
            }
            let joined = match &ticket {
                Some(ticket) => Some(membership.renew(ticket).await),
                None => {
                    membership.leave().await;
                    None
                }
            };
            if let Some(ready) = ready.take() {
                let _ = ready.send(());
            }
            failures = if joined == Some(Joined::NoAnswer) { failures + 1 } else { 0 };
            if failures == MAX_FAILURES {
                ticket = None;
                failures = 0;
            }
            sleep(match joined {
                Some(Joined::Connected) | None => JOIN_INTERVAL,
                Some(Joined::Waiting | Joined::NoAnswer) => RETRY_INTERVAL,
            })
            .await;
        }
    };
    tokio::select! {
        _ = ep.closed() => {}
        () = work => {}
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ticket_text_round_trips() {
        let mut token = TunnelToken::default();
        for (index, byte) in token.iter_mut().enumerate() {
            *byte = (index * 17) as u8;
        }
        let ticket = Ticket { program: SocketAddrV4::new(Ipv4Addr::LOCALHOST, 50123), token };
        let text = ticket.to_string();
        assert_eq!(text, "127.0.0.1:50123/00112233445566778899aabbccddeeff");
        assert_eq!(text.parse(), Ok(ticket));
    }

    #[test]
    fn debug_text_hides_the_token() {
        let ticket = Ticket {
            program: SocketAddrV4::new(Ipv4Addr::LOCALHOST, 50123),
            token: [0xab; 16],
        };
        assert_eq!(format!("{ticket:?}"), "Ticket(127.0.0.1:50123)");
    }

    #[test]
    fn wrong_tickets_are_refused() {
        for text in [
            "",
            "127.0.0.1:50123",
            "127.0.0.1:50123/",
            "127.0.0.1:50123/00112233445566778899aabbccddee",
            "127.0.0.1:50123/zz112233445566778899aabbccddeeff",
            "127.0.0.1:50123/令牌令牌令牌令牌令牌aa",
            "192.0.2.1:50123/00112233445566778899aabbccddeeff",
        ] {
            assert_eq!(text.parse::<Ticket>(), Err(InvalidTicket), "{text}");
        }
    }
}
