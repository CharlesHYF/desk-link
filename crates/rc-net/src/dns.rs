/*!
 * 为网络端点解析域名，自带解析器查不到地址时改用操作系统的解析结果
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    io,
    net::{IpAddr, Ipv4Addr, Ipv6Addr},
    pin::Pin,
    time::Duration,
};

use iroh::dns::{BoxIter, DnsError, DnsResolver, Resolver, TxtRecordData};

/// 自带解析器先单独查询的时间，超过后操作系统同时开始解析。
const PRIMARY_HEAD_START: Duration = Duration::from_millis(500);

/// 自带解析器单次查询的上限，网络库在外层另有更短的超时。
const PRIMARY_TIMEOUT: Duration = Duration::from_secs(5);

type BoxFuture<T> = Pin<Box<dyn Future<Output = T> + Send>>;
type SystemLookup = fn(String) -> BoxFuture<io::Result<Vec<IpAddr>>>;

/// 创建网络端点使用的域名解析器。
pub fn build_resolver() -> DnsResolver {
    build_with_fallback(DnsResolver::new(), query_system)
}

fn build_with_fallback(primary: DnsResolver, system: SystemLookup) -> DnsResolver {
    DnsResolver::custom(FallbackResolver { primary, system })
}

fn query_system(host: String) -> BoxFuture<io::Result<Vec<IpAddr>>> {
    Box::pin(async move {
        let mut addrs = Vec::new();
        for addr in tokio::net::lookup_host((host.as_str(), 0)).await? {
            addrs.push(addr.ip());
        }
        Ok(addrs)
    })
}

/// 部分路由器和虚拟机的 DNS 转发不兼容 EDNS，自带解析器会得到空结果，操作系统解析不受影响。
#[derive(Debug)]
struct FallbackResolver {
    primary: DnsResolver,
    system: SystemLookup,
}

impl FallbackResolver {
    /// 返回先得到的非空结果；两边都没有地址时返回自带解析器的结果。
    async fn query<T>(
        primary: impl Future<Output = Result<Vec<T>, DnsError>>,
        system: BoxFuture<io::Result<Vec<IpAddr>>>,
        select_family: fn(IpAddr) -> Option<T>,
    ) -> Result<BoxIter<T>, DnsError>
    where
        T: Send + 'static,
    {
        tokio::pin!(primary);
        let mut primary_result = tokio::time::timeout(PRIMARY_HEAD_START, &mut primary)
            .await
            .ok();
        if let Some(Ok(addrs)) = &mut primary_result
            && !addrs.is_empty()
        {
            return Ok(Box::new(std::mem::take(addrs).into_iter()));
        }

        let system = async {
            let mut selected = Vec::new();
            for addr in system.await.unwrap_or_default() {
                selected.extend(select_family(addr));
            }
            selected
        };
        tokio::pin!(system);
        let mut is_system_done = false;
        loop {
            tokio::select! {
                result = &mut primary, if primary_result.is_none() => {
                    if let Ok(addrs) = &result
                        && !addrs.is_empty()
                    {
                        return Ok(Box::new(result?.into_iter()));
                    }
                    primary_result = Some(result);
                }
                addrs = &mut system, if !is_system_done => {
                    if !addrs.is_empty() {
                        return Ok(Box::new(addrs.into_iter()));
                    }
                    is_system_done = true;
                }
            }

            if is_system_done && let Some(result) = primary_result.take() {
                return Ok(Box::new(result?.into_iter()));
            }
        }
    }
}

impl Resolver for FallbackResolver {
    fn lookup_ipv4(&self, host: String) -> BoxFuture<Result<BoxIter<Ipv4Addr>, DnsError>> {
        let primary = self.primary.clone();
        let system = (self.system)(host.clone());
        Box::pin(Self::query(
            async move {
                let mut addrs = Vec::new();
                for addr in primary.lookup_ipv4(host, PRIMARY_TIMEOUT).await? {
                    addrs.extend(select_ipv4(addr));
                }
                Ok(addrs)
            },
            system,
            select_ipv4,
        ))
    }

    fn lookup_ipv6(&self, host: String) -> BoxFuture<Result<BoxIter<Ipv6Addr>, DnsError>> {
        let primary = self.primary.clone();
        let system = (self.system)(host.clone());
        Box::pin(Self::query(
            async move {
                let mut addrs = Vec::new();
                for addr in primary.lookup_ipv6(host, PRIMARY_TIMEOUT).await? {
                    addrs.extend(select_ipv6(addr));
                }
                Ok(addrs)
            },
            system,
            select_ipv6,
        ))
    }

    fn lookup_txt(&self, host: String) -> BoxFuture<Result<BoxIter<TxtRecordData>, DnsError>> {
        let primary = self.primary.clone();
        Box::pin(async move {
            let mut records = Vec::new();
            for record in primary.lookup_txt(host, PRIMARY_TIMEOUT).await? {
                records.push(record);
            }
            Ok(Box::new(records.into_iter()) as BoxIter<TxtRecordData>)
        })
    }

    fn clear_cache(&self) {
        self.primary.clear_cache();
    }

    fn reset(&self) -> Box<dyn Resolver> {
        self.primary.reset();
        Box::new(Self {
            primary: self.primary.clone(),
            system: self.system,
        })
    }
}

fn select_ipv4(addr: IpAddr) -> Option<Ipv4Addr> {
    match addr {
        IpAddr::V4(ipv4) => Some(ipv4),
        IpAddr::V6(_) => None,
    }
}

fn select_ipv6(addr: IpAddr) -> Option<Ipv6Addr> {
    match addr {
        IpAddr::V6(ipv6) => Some(ipv6),
        IpAddr::V4(_) => None,
    }
}

#[cfg(test)]
mod tests {
    use std::net::SocketAddr;

    use tokio::net::UdpSocket;

    use super::*;

    const LOOKUP_TIMEOUT: Duration = Duration::from_secs(3);

    /// 查询报文头部长度与末尾 OPT 记录长度，均为字节。
    const HEADER_LEN: usize = 12;
    const OPT_LEN: usize = 11;

    /// 本机测试 DNS 服务的应答方式。
    #[derive(Clone, Copy, PartialEq)]
    enum ReplyMode {
        Healthy,
        MalformedEdns,
        Silent,
    }

    async fn spawn_nameserver(mode: ReplyMode) -> SocketAddr {
        let socket = UdpSocket::bind("127.0.0.1:0").await.unwrap();
        let addr = socket.local_addr().unwrap();
        tokio::spawn(async move {
            let mut query = [0u8; 512];
            while let Ok((len, from)) = socket.recv_from(&mut query).await {
                if mode == ReplyMode::Silent || len < HEADER_LEN + OPT_LEN {
                    continue;
                }

                // VMware 的 NAT 会原样带回 OPT 记录却不计入附加段，解析方因此读不到后面的 A 记录
                let question_end = if mode == ReplyMode::MalformedEdns {
                    len
                } else {
                    len - OPT_LEN
                };
                let mut reply = query[..question_end].to_vec();
                reply[2..HEADER_LEN].copy_from_slice(&[0x84, 0, 0, 1, 0, 1, 0, 0, 0, 0]);
                reply.extend_from_slice(&[0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 5, 0, 4, 192, 0, 2, 7]);
                socket.send_to(&reply, from).await.unwrap();
            }
        });
        addr
    }

    /// 代替操作系统解析，同时返回 IPv4 与 IPv6 地址。
    fn query_fake_system(_host: String) -> BoxFuture<io::Result<Vec<IpAddr>>> {
        Box::pin(async {
            Ok(vec![
                "203.0.113.9".parse().unwrap(),
                "2001:db8::9".parse().unwrap(),
            ])
        })
    }

    async fn build_test_resolver(mode: ReplyMode) -> DnsResolver {
        let nameserver = spawn_nameserver(mode).await;
        build_with_fallback(DnsResolver::with_nameserver(nameserver), query_fake_system)
    }

    #[tokio::test]
    async fn malformed_edns_reply_uses_system_addresses() {
        let resolver = build_test_resolver(ReplyMode::MalformedEdns).await;
        let ipv4: Vec<IpAddr> = resolver
            .lookup_ipv4("relay.example.com.", LOOKUP_TIMEOUT)
            .await
            .unwrap()
            .collect();
        let ipv6: Vec<IpAddr> = resolver
            .lookup_ipv6("relay.example.com.", LOOKUP_TIMEOUT)
            .await
            .unwrap()
            .collect();
        assert_eq!(ipv4, vec!["203.0.113.9".parse::<IpAddr>().unwrap()]);
        assert_eq!(ipv6, vec!["2001:db8::9".parse::<IpAddr>().unwrap()]);
    }

    #[tokio::test]
    async fn silent_nameserver_uses_system_addresses() {
        let resolver = build_test_resolver(ReplyMode::Silent).await;
        let ipv4: Vec<IpAddr> = resolver
            .lookup_ipv4("relay.example.com.", LOOKUP_TIMEOUT)
            .await
            .unwrap()
            .collect();
        assert_eq!(ipv4, vec!["203.0.113.9".parse::<IpAddr>().unwrap()]);
    }

    #[tokio::test]
    async fn empty_results_on_both_sides_stay_empty() {
        let nameserver = spawn_nameserver(ReplyMode::MalformedEdns).await;
        let resolver = build_with_fallback(DnsResolver::with_nameserver(nameserver), |_host| {
            Box::pin(async { Ok(Vec::new()) })
        });
        let mut ipv4 = resolver
            .lookup_ipv4("relay.example.com.", LOOKUP_TIMEOUT)
            .await
            .unwrap();
        assert_eq!(ipv4.next(), None);
    }

    #[tokio::test]
    async fn primary_answer_is_used_first() {
        let resolver = build_test_resolver(ReplyMode::Healthy).await;
        let ipv4: Vec<IpAddr> = resolver
            .lookup_ipv4("relay.example.com.", LOOKUP_TIMEOUT)
            .await
            .unwrap()
            .collect();
        assert_eq!(ipv4, vec!["192.0.2.7".parse::<IpAddr>().unwrap()]);
    }
}
