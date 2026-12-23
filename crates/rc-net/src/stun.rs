/*!
 * 向国内外的 STUN 服务器查询本机的公网 IPv4 地址，并交给网络端点用来直连
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    collections::BTreeSet,
    net::{Ipv4Addr, SocketAddr, SocketAddrV4},
    time::Duration,
};

use iroh::{Endpoint, EndpointAddr, Watcher};
use tokio::{
    task::JoinSet,
    time::{Instant, sleep, timeout, timeout_at},
};

/// 查询地址的服务器，以及它是否在国内。
const SERVERS: [(&str, bool); 6] = [
    ("stun.chat.bilibili.com:3478", true),
    ("stun.miwifi.com:3478", true),
    ("stun.douyucdn.cn:18000", true),
    ("stun.cloudflare.com:3478", false),
    ("stun.nextcloud.com:3478", false),
    ("stun.freeswitch.org:3478", false),
];

/// 至少这么多台服务器给出相同结果才采信。
const MIN_AGREED: usize = 2;

/// 一轮查询的上限，包含解析域名的时间。
const ROUND_LIMIT: Duration = Duration::from_millis(2500);

/// 查到地址后定时再问一次，让路由器保留这个端口的映射。
const KEEP_INTERVAL: Duration = Duration::from_secs(25);

/// 没有查到地址时，隔这么久再查一轮。
const RETRY_INTERVAL: Duration = Duration::from_secs(300);

/// 网卡地址变化后等待其余变化到达的时间。
const NETWORK_SETTLE: Duration = Duration::from_millis(500);

/// 一台服务器的回答。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct Reply {
    server: SocketAddrV4,
    is_domestic: bool,
    mapped: SocketAddrV4,
}

/// 已采信的公网地址，以及给出它的服务器。
#[derive(Clone, Debug, PartialEq, Eq)]
struct Mapping {
    mapped: SocketAddrV4,
    servers: Vec<SocketAddrV4>,
}

/// 持续维护端点的公网 IPv4 地址，直到端点关闭。`is_wanted` 为假时不联系任何服务器。
pub async fn keep_public_addr(ep: Endpoint, is_wanted: impl Fn() -> bool) {
    tokio::select! {
        _ = ep.closed() => {}
        _ = maintain(&ep, is_wanted) => {}
    }
}

async fn maintain(ep: &Endpoint, is_wanted: impl Fn() -> bool) {
    let mut known: Option<Mapping> = None;
    loop {
        let next = if !is_wanted() {
            None
        } else if let Some(mapping) = &known
            && confirm(ep, mapping).await
        {
            known.clone()
        } else {
            query_round(ep).await
        };

        let (old, new) = (known.map(|m| m.mapped), next.as_ref().map(|m| m.mapped));
        if old != new {
            tracing::info!(?new, "public IPv4 address from STUN");
            if let Some(addr) = old {
                ep.remove_external_addr(&addr.into()).await;
            }
            if let Some(addr) = new {
                ep.add_external_addr(addr.into()).await;
            }
        }
        let is_settled = next.is_some() || !is_wanted();
        known = next;
        wait_for_network_change(
            ep,
            if is_settled {
                KEEP_INTERVAL
            } else {
                RETRY_INTERVAL
            },
        )
        .await;
    }
}

/// 再问一次给出过这个地址的服务器，有一台仍给出相同结果就继续使用。
async fn confirm(ep: &Endpoint, mapping: &Mapping) -> bool {
    let targets = mapping.servers.iter().map(|server| (*server, false));
    let mut queries = ask_all(ep, targets);
    let deadline = Instant::now() + ROUND_LIMIT;
    while let Ok(Some(reply)) = timeout_at(deadline, queries.join_next()).await {
        if let Ok(Some(reply)) = reply {
            return reply.mapped == mapping.mapped;
        }
    }
    false
}

/// 同时解析并询问全部服务器。
async fn query_round(ep: &Endpoint) -> Option<Mapping> {
    let mut lookups = JoinSet::new();
    for (host, is_domestic) in SERVERS {
        let ep = ep.clone();
        lookups.spawn(async move {
            let server = tokio::net::lookup_host(host)
                .await
                .ok()?
                .find_map(|addr| match addr {
                    SocketAddr::V4(addr) => Some(addr),
                    SocketAddr::V6(_) => None,
                })?;
            ask(ep, server, is_domestic).await
        });
    }
    collect(lookups).await
}

fn ask_all(
    ep: &Endpoint,
    targets: impl Iterator<Item = (SocketAddrV4, bool)>,
) -> JoinSet<Option<Reply>> {
    let mut queries = JoinSet::new();
    for (server, is_domestic) in targets {
        queries.spawn(ask(ep.clone(), server, is_domestic));
    }
    queries
}

async fn ask(ep: Endpoint, server: SocketAddrV4, is_domestic: bool) -> Option<Reply> {
    let mapped = timeout(ROUND_LIMIT, ep.stun_binding(server))
        .await
        .ok()?
        .ok()?;
    Some(Reply {
        server,
        is_domestic,
        mapped,
    })
}

/// 收集回答。有国内服务器参与的一致结果立即采用，否则等到这一轮结束。
async fn collect(mut queries: JoinSet<Option<Reply>>) -> Option<Mapping> {
    let deadline = Instant::now() + ROUND_LIMIT;
    let mut replies: Vec<Reply> = Vec::new();
    while let Ok(Some(reply)) = timeout_at(deadline, queries.join_next()).await {
        let Ok(Some(reply)) = reply else { continue };
        replies.push(reply);
        let chosen = choose_mapping(&replies);
        if replies
            .iter()
            .any(|r| r.is_domestic && chosen.as_ref().is_some_and(|m| m.mapped == r.mapped))
        {
            return chosen;
        }
    }
    choose_mapping(&replies)
}

/// 选出至少两台不同服务器都给出的公网地址，有国内服务器给出的优先，其次看台数。
/// 代理会让国外服务器看到代理出口的地址，国内服务器看到的才是自己的线路。
fn choose_mapping(replies: &[Reply]) -> Option<Mapping> {
    let mapped: BTreeSet<SocketAddrV4> =
        replies.iter().map(|r| r.mapped).filter(is_usable).collect();
    let mut best: Option<(bool, Mapping)> = None;
    for mapped in mapped {
        let agreed = || replies.iter().filter(move |r| r.mapped == mapped);
        let hosts: BTreeSet<Ipv4Addr> = agreed().map(|r| *r.server.ip()).collect();
        if hosts.len() < MIN_AGREED {
            continue;
        }
        let is_domestic = agreed().any(|r| r.is_domestic);
        let servers: Vec<SocketAddrV4> = agreed().map(|r| r.server).collect();
        let is_better = best
            .as_ref()
            .is_none_or(|(d, m)| (is_domestic, servers.len()) > (*d, m.servers.len()));
        if is_better {
            best = Some((is_domestic, Mapping { mapped, servers }));
        }
    }
    best.map(|(_, mapping)| mapping)
}

fn is_usable(addr: &SocketAddrV4) -> bool {
    let ip = addr.ip();
    addr.port() != 0
        && !ip.is_private()
        && !ip.is_loopback()
        && !ip.is_link_local()
        && !ip.is_unspecified()
}

/// 等到本机网卡地址变化，或等满 `limit`。
async fn wait_for_network_change(ep: &Endpoint, limit: Duration) {
    let mut watcher = ep.watch_addr();
    let before = local_ipv4(&watcher.get());
    let changed = async {
        while let Ok(now) = watcher.updated().await {
            if local_ipv4(&now) != before {
                return sleep(NETWORK_SETTLE).await;
            }
        }
        std::future::pending().await
    };
    let _ = timeout(limit, changed).await;
}

/// 网卡自己的 IPv4 地址，不含查到的公网地址，否则写入地址会被当成换了网络。
fn local_ipv4(addr: &EndpointAddr) -> BTreeSet<Ipv4Addr> {
    let ipv4 = addr.ip_addrs().filter_map(|a| match a {
        SocketAddr::V4(a) => Some(*a.ip()),
        SocketAddr::V6(_) => None,
    });
    ipv4.filter(|ip| ip.is_private() || crate::net::is_tailnet((*ip).into()))
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use iroh::endpoint::presets;
    use tokio::net::UdpSocket;

    const HOME: &str = "8.8.4.4:5000";
    const PROXY: &str = "9.9.9.9:6000";

    fn addr(text: &str) -> SocketAddrV4 {
        text.parse().unwrap()
    }

    fn reply(server: u8, is_domestic: bool, mapped: &str) -> Reply {
        Reply {
            server: SocketAddrV4::new(Ipv4Addr::new(1, 1, 1, server), 3478),
            is_domestic,
            mapped: addr(mapped),
        }
    }

    fn chosen(replies: &[Reply]) -> Option<SocketAddrV4> {
        choose_mapping(replies).map(|m| m.mapped)
    }

    #[test]
    fn one_answer_is_not_enough() {
        assert_eq!(chosen(&[]), None);
        assert_eq!(chosen(&[reply(1, true, HOME)]), None);
        assert_eq!(
            chosen(&[reply(1, true, HOME), reply(1, true, HOME)]),
            None,
            "同一台服务器只算一次"
        );
        assert_eq!(
            chosen(&[reply(1, true, HOME), reply(2, false, HOME)]),
            Some(addr(HOME))
        );
    }

    #[test]
    fn symmetric_nat_yields_no_address() {
        let replies = [
            reply(1, true, "8.8.4.4:5000"),
            reply(2, false, "8.8.4.4:5001"),
            reply(3, false, "8.8.4.4:5002"),
        ];
        assert_eq!(chosen(&replies), None);
    }

    #[test]
    fn domestic_answers_win_over_a_proxy_exit() {
        let mut replies = vec![
            reply(1, false, PROXY),
            reply(2, false, PROXY),
            reply(3, false, PROXY),
        ];
        assert_eq!(chosen(&replies), Some(addr(PROXY)));
        replies.extend([reply(4, true, HOME), reply(5, false, HOME)]);
        assert_eq!(chosen(&replies), Some(addr(HOME)));
    }

    #[test]
    fn local_addresses_are_not_public() {
        for bad in [
            "192.168.1.2:5000",
            "127.0.0.1:5000",
            "0.0.0.0:5000",
            "8.8.4.4:0",
        ] {
            assert_eq!(
                chosen(&[reply(1, true, bad), reply(2, false, bad)]),
                None,
                "{bad}"
            );
        }
    }

    /// 应答查询的本机服务器。`mapped` 为空时如实返回来源地址，`skip` 是先不应答的次数。
    async fn serve(mapped: Option<SocketAddrV4>, mut skip: usize) -> SocketAddrV4 {
        let socket = UdpSocket::bind("127.0.0.1:0").await.unwrap();
        let SocketAddr::V4(local) = socket.local_addr().unwrap() else {
            unreachable!()
        };
        tokio::spawn(async move {
            let mut request = [0; 64];
            loop {
                let (len, from) = socket.recv_from(&mut request).await.unwrap();
                let SocketAddr::V4(from) = from else { continue };
                assert_eq!((len, &request[..2]), (20, &[0, 1][..]));
                if skip > 0 {
                    skip -= 1;
                    continue;
                }
                let told = mapped.unwrap_or(from);
                let mut answer = vec![1, 1, 0, 12];
                answer.extend(&request[4..20]);
                answer.extend([0, 0x20, 0, 8, 0, 1]);
                answer.extend((told.port() ^ 0x2112).to_be_bytes());
                answer.extend((u32::from(*told.ip()) ^ 0x2112_A442).to_be_bytes());
                socket.send_to(&answer, from).await.unwrap();
            }
        });
        local
    }

    async fn local_endpoint() -> Endpoint {
        Endpoint::builder(presets::Minimal)
            .relay_mode(iroh::RelayMode::Disabled)
            .bind_addr("127.0.0.1:0")
            .unwrap()
            .bind()
            .await
            .unwrap()
    }

    #[tokio::test]
    async fn asks_from_the_socket_that_carries_quic() {
        let ep = local_endpoint().await;
        let own = ep
            .bound_sockets()
            .into_iter()
            .find(SocketAddr::is_ipv4)
            .unwrap();
        let server = serve(None, 1).await;
        let mapped = timeout(ROUND_LIMIT, ep.stun_binding(server))
            .await
            .expect("丢了一个包也能查到")
            .unwrap();
        assert_eq!(SocketAddr::V4(mapped), own);
        ep.close().await;
        assert!(ep.stun_binding(server).await.is_err());
    }

    #[tokio::test]
    async fn agreed_address_is_confirmed_until_it_changes() {
        let ep = local_endpoint().await;
        let home = Some(addr(HOME));
        let (first, second) = (serve(home, 0).await, serve(home, 0).await);
        let queries = ask_all(&ep, [(first, true), (second, false)].into_iter());
        assert!(
            collect(queries).await.is_none(),
            "同一台机器的两个端口只算一台服务器"
        );

        let mapping = Mapping {
            mapped: addr(HOME),
            servers: vec![first, second],
        };
        assert!(confirm(&ep, &mapping).await);
        assert!(
            !confirm(
                &ep,
                &Mapping {
                    mapped: addr(PROXY),
                    ..mapping
                }
            )
            .await
        );
        ep.close().await;
    }

    /// 访问真实服务器，需要能上网，用 `--ignored` 运行。只打印耗时和台数，不打印地址。
    #[tokio::test]
    #[ignore]
    async fn real_servers_agree_and_endpoint_announces_the_address() {
        let ep = Endpoint::builder(presets::Minimal)
            .relay_mode(iroh::RelayMode::Disabled)
            .bind()
            .await
            .unwrap();
        let start = Instant::now();
        let mapping = query_round(&ep).await.expect("至少两台服务器给出相同结果");
        println!(
            "用时 {} 毫秒，{} 台一致",
            start.elapsed().as_millis(),
            mapping.servers.len()
        );
        assert!(confirm(&ep, &mapping).await);

        tokio::spawn(keep_public_addr(ep.clone(), || true));
        let mut watcher = ep.watch_addr();
        let is_announced = async {
            while !watcher
                .get()
                .ip_addrs()
                .any(|a| *a == SocketAddr::V4(mapping.mapped))
            {
                watcher.updated().await.unwrap();
            }
        };
        timeout(ROUND_LIMIT * 2, is_announced)
            .await
            .expect("端点对外告知查到的地址");
        ep.close().await;
    }
}
