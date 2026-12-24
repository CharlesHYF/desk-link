/*!
 * 代理软件用虚拟网卡接管全部流量时，为直连数据选择真实网卡的地址
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    collections::HashMap,
    net::{IpAddr, Ipv4Addr, Ipv6Addr, SocketAddr, UdpSocket},
    sync::{
        Mutex, MutexGuard, Once, PoisonError,
        atomic::{AtomicBool, Ordering},
    },
    time::{Duration, Instant},
};

use rc_net::{net::is_public_v6, stun::is_fake};

use crate::{log, tailnet::RealInterfaces};

/// 重新读取网卡的间隔，也是代理软件打开后最长要多久才会绕开。
const REFRESH_INTERVAL: Duration = Duration::from_secs(3);

/// 每个目标的判断结果保留这么久。
const SOURCE_TTL: Duration = Duration::from_secs(5);

/// 保留结果的目标数量上限。
const MAX_SOURCES: usize = 256;

/// 用来判断默认线路的公网地址，只查询路由，不发送数据。
const IPV4_TARGET: Ipv4Addr = Ipv4Addr::new(223, 5, 5, 5);
const IPV6_TARGETS: [Ipv6Addr; 2] =
    [Ipv6Addr::new(0x2400, 0x3200, 0, 0, 0, 0, 0, 1), Ipv6Addr::new(0x2001, 0x4860, 0x4860, 0, 0, 0, 0, 0x8888)];

/// 代理软件的虚拟网卡名称或描述里会出现的词，不包括 VPN 软件。
const PROXY_WORDS: [&str; 10] =
    ["clash", "mihomo", "meta tunnel", "sing-box", "singbox", "sing-tun", "v2ray", "xray", "nekoray", "shadowsocks"];

static IS_ENABLED: AtomicBool = AtomicBool::new(true);

/// 设置打开，并且找到了代理软件的虚拟网卡。为假时每次发送只多读这一个值。
static IS_ACTIVE: AtomicBool = AtomicBool::new(false);

static STATE: Mutex<State> = Mutex::new(State { interfaces: Vec::new(), sources: None });

/// 选择来源地址要用到的网卡信息。
#[derive(Clone, Debug, PartialEq, Eq)]
struct Interface {
    index: u32,
    is_proxy: bool,
    is_virtual: bool,
    /// 系统把它当作上网用的网卡，只有 macOS 使用。
    is_default: bool,
    addresses: Vec<IpAddr>,
}

struct State {
    interfaces: Vec<Interface>,
    sources: Option<HashMap<IpAddr, (Instant, Option<Route>)>>,
}

/// 从一块网卡到目标的线路。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct Route {
    index: u32,
    source: IpAddr,
    /// 越小越优先。
    metric: u32,
}

/// 查询系统路由的函数，测试时替换。
trait Routes {
    /// 系统为目标选择的线路。
    fn chosen(&self, target: SocketAddr, interfaces: &[Interface]) -> Option<Route>;
    /// 只用指定网卡时的线路。
    fn through(&self, target: SocketAddr, interface: &Interface) -> Option<Route>;
}

struct SystemRoutes;

/// 让本进程的直连数据在发送前选择网卡，重复调用只有第一次有效。
pub fn install() {
    static STARTED: Once = Once::new();
    STARTED.call_once(|| {
        refresh();
        iroh::endpoint::set_source_picker(pick_source);
        let spawned = std::thread::Builder::new().name("proxy-bypass".into()).spawn(|| {
            loop {
                std::thread::sleep(REFRESH_INTERVAL);
                refresh();
            }
        });
        if let Err(e) = spawned {
            log!("proxy bypass: thread: {e}");
        }
    });
}

/// 按设置打开或关闭，马上生效。
pub fn set_enabled(is_enabled: bool) {
    if IS_ENABLED.swap(is_enabled, Ordering::SeqCst) != is_enabled {
        refresh();
    }
}

/// 重新读取网卡，更新是否需要绕开。
pub fn refresh() {
    let interfaces = if IS_ENABLED.load(Ordering::SeqCst) { read_interfaces() } else { Vec::new() };
    let is_active = interfaces.iter().any(|interface| interface.is_proxy);
    {
        let mut state = lock_state();
        if state.interfaces != interfaces {
            state.interfaces = interfaces;
            state.sources = None;
        }
    }
    if IS_ACTIVE.swap(is_active, Ordering::SeqCst) != is_active {
        log!("proxy bypass: {}", if is_active { "a proxy adapter is up, going around it" } else { "not needed" });
    }
    rc_net::stun::set_past_proxy(is_active);
}

/// 目标是否会绕开代理软件的虚拟网卡。
pub fn is_bypassed(target: SocketAddr) -> bool {
    real_route(target).is_some()
}

/// 真实网卡能否直接使用公网 IPv6。代理软件禁止 IPv6 时，系统会拒绝这里的连接。
pub fn can_use_ipv6() -> bool {
    IPV6_TARGETS.iter().any(|ip| {
        let target = SocketAddr::from((*ip, 53));
        let Some(route) = real_route(target) else { return false };
        UdpSocket::bind((route.source, 0)).and_then(|socket| socket.connect(target)).is_ok()
    })
}

/// 内置 Tailscale 要改用的网卡。
pub fn real_interfaces() -> RealInterfaces {
    let index_for = |ip: IpAddr| real_route((ip, 53).into()).map_or(0, |route| route.index);
    RealInterfaces { ipv4: index_for(IPV4_TARGET.into()), ipv6: index_for(IPV6_TARGETS[0].into()) }
}

/// 发送前由网络库调用，`source` 是原本要用的来源地址。
fn pick_source(target: SocketAddr, source: Option<IpAddr>) -> Option<IpAddr> {
    if !IS_ACTIVE.load(Ordering::Relaxed) {
        return source;
    }
    if let Some(source) = source
        && !belongs_to_proxy(source, &lock_state().interfaces)
    {
        return Some(source);
    }
    real_route(target).map(|route| route.source).or(source)
}

/// 目标原本要经过代理软件的虚拟网卡时，返回真实网卡的线路。
fn real_route(target: SocketAddr) -> Option<Route> {
    if !IS_ACTIVE.load(Ordering::Relaxed) || !is_worth_checking(target.ip()) {
        return None;
    }
    let mut state = lock_state();
    if let Some((read_at, route)) = state.sources.as_ref().and_then(|sources| sources.get(&target.ip()))
        && read_at.elapsed() < SOURCE_TTL
    {
        return *route;
    }
    let route = choose_route(target, &state.interfaces, &SystemRoutes);
    let sources = state.sources.get_or_insert_default();
    if sources.len() >= MAX_SOURCES {
        sources.clear();
    }
    sources.insert(target.ip(), (Instant::now(), route));
    route
}

/// 系统选中代理网卡时改用真实网卡里最优先的一块，其他情况返回 `None`，不做改动。
fn choose_route(target: SocketAddr, interfaces: &[Interface], routes: &impl Routes) -> Option<Route> {
    let chosen = routes.chosen(target, interfaces)?;
    let is_through_proxy = interfaces.iter().any(|interface| interface.index == chosen.index && interface.is_proxy);
    if !is_through_proxy {
        return None;
    }
    let real = interfaces.iter().filter(|interface| !interface.is_virtual && !interface.is_proxy);
    real.filter_map(|interface| routes.through(target, interface))
        .filter(|route| is_usable_source(route.source))
        .min_by_key(|route| (route.metric, route.index))
}

/// 本机、局域网广播和代理软件的假地址都不需要绕开。
fn is_worth_checking(target: IpAddr) -> bool {
    match target {
        IpAddr::V4(ip) => {
            let is_special = ip.is_loopback() || ip.is_link_local() || ip.is_multicast();
            !is_special && !ip.is_broadcast() && !ip.is_unspecified() && !is_fake(ip)
        }
        IpAddr::V6(ip) => is_public_v6(&ip),
    }
}

fn is_usable_source(source: IpAddr) -> bool {
    match source {
        IpAddr::V4(ip) => !ip.is_unspecified() && crate::discovery::usable_ipv4(ip),
        IpAddr::V6(ip) => is_public_v6(&ip),
    }
}

fn belongs_to_proxy(address: IpAddr, interfaces: &[Interface]) -> bool {
    interfaces.iter().any(|interface| interface.is_proxy && interface.addresses.contains(&address))
}

/// 按地址段和名称认出代理软件的虚拟网卡，`label` 是名称、别名和描述。
fn is_proxy_adapter(label: &str, addresses: &[IpAddr]) -> bool {
    let has_fake_address = addresses.iter().any(|address| matches!(address, IpAddr::V4(ip) if is_fake(*ip)));
    let lower = label.to_lowercase();
    let is_named_meta = lower.split_whitespace().any(|word| word == "meta");
    has_fake_address || is_named_meta || PROXY_WORDS.iter().any(|word| lower.contains(word))
}

fn lock_state() -> MutexGuard<'static, State> {
    STATE.lock().unwrap_or_else(PoisonError::into_inner)
}

fn read_interfaces() -> Vec<Interface> {
    #[cfg(windows)]
    let found = netdev_snapshot::address_snapshot();
    #[cfg(target_os = "macos")]
    let found = netdev::get_interfaces();
    let mut interfaces = Vec::new();
    for found in found {
        if !found.is_up() || found.is_loopback() {
            continue;
        }
        let (alias, description) = (found.friendly_name.as_deref(), found.description.as_deref());
        let label = crate::discovery::format_interface_label(&found.name, alias, description);
        let ipv4 = found.ipv4.iter().map(|network| IpAddr::V4(network.addr()));
        let ipv6 = found.ipv6.iter().map(|network| IpAddr::V6(network.addr()));
        let addresses: Vec<IpAddr> = ipv4.chain(ipv6).collect();
        #[cfg(target_os = "macos")]
        use netdev::interface::types::InterfaceType;
        #[cfg(windows)]
        use netdev_snapshot::interface::types::InterfaceType;
        let is_tunnel = matches!(found.if_type, InterfaceType::Tunnel | InterfaceType::ProprietaryVirtual);
        interfaces.push(Interface {
            index: found.index,
            is_proxy: is_proxy_adapter(&label, &addresses),
            is_virtual: crate::discovery::is_virtual_adapter_label(&label)
                || crate::discovery::is_overlay_or_tun_with_tunnel(&label, is_tunnel),
            #[cfg(windows)]
            is_default: false,
            #[cfg(target_os = "macos")]
            is_default: found.default,
            addresses,
        });
    }
    interfaces
}

#[cfg(windows)]
impl Routes for SystemRoutes {
    fn chosen(&self, target: SocketAddr, _: &[Interface]) -> Option<Route> {
        find_route(target, None)
    }

    fn through(&self, target: SocketAddr, interface: &Interface) -> Option<Route> {
        find_route(target, Some(interface.index))
    }
}

#[cfg(windows)]
fn find_route(target: SocketAddr, index: Option<u32>) -> Option<Route> {
    let route = crate::net::windows_best_route(target, index)?;
    Some(Route { index: route.index, source: route.source?, metric: route.metric })
}

#[cfg(target_os = "macos")]
impl Routes for SystemRoutes {
    fn chosen(&self, target: SocketAddr, interfaces: &[Interface]) -> Option<Route> {
        let source = local_address(target, None)?;
        let interface = interfaces.iter().find(|interface| interface.addresses.contains(&source))?;
        Some(Route { index: interface.index, source, metric: 0 })
    }

    fn through(&self, target: SocketAddr, interface: &Interface) -> Option<Route> {
        let source = local_address(target, Some(interface.index))?;
        Some(Route { index: interface.index, source, metric: u32::from(!interface.is_default) })
    }
}

/// 系统向目标发送时使用的本机地址，可以限定网卡。只查询路由，不发送数据。
#[cfg(target_os = "macos")]
fn local_address(target: SocketAddr, index: Option<u32>) -> Option<IpAddr> {
    use std::os::fd::AsRawFd;

    let any: IpAddr = if target.is_ipv4() { Ipv4Addr::UNSPECIFIED.into() } else { Ipv6Addr::UNSPECIFIED.into() };
    let socket = UdpSocket::bind((any, 0)).ok()?;
    if let Some(index) = index {
        let (level, option) = if target.is_ipv4() {
            (libc::IPPROTO_IP, libc::IP_BOUND_IF)
        } else {
            (libc::IPPROTO_IPV6, libc::IPV6_BOUND_IF)
        };
        let size = std::mem::size_of::<u32>() as libc::socklen_t;
        // SAFETY: 套接字在调用期间有效，选项的值是 4 字节的网卡编号
        let status = unsafe { libc::setsockopt(socket.as_raw_fd(), level, option, (&raw const index).cast(), size) };
        if status != 0 {
            return None;
        }
    }
    socket.connect(target).ok()?;
    Some(socket.local_addr().ok()?.ip())
}

#[cfg(test)]
mod tests {
    use super::*;

    const WIFI: u32 = 8;
    const PROXY: u32 = 24;

    /// 系统选中的网卡，以及每块网卡能给出的来源地址和优先级。
    struct FakeRoutes {
        chosen: u32,
        through: Vec<(u32, &'static str, u32)>,
    }

    impl Routes for FakeRoutes {
        fn chosen(&self, _: SocketAddr, _: &[Interface]) -> Option<Route> {
            Some(Route { index: self.chosen, source: ip("198.18.0.1"), metric: 0 })
        }

        fn through(&self, _: SocketAddr, interface: &Interface) -> Option<Route> {
            let found = self.through.iter().find(|(index, _, _)| *index == interface.index)?;
            Some(Route { index: found.0, source: ip(found.1), metric: found.2 })
        }
    }

    fn ip(text: &str) -> IpAddr {
        text.parse().unwrap()
    }

    fn adapter(index: u32, is_proxy: bool, is_virtual: bool) -> Interface {
        Interface { index, is_proxy, is_virtual, is_default: false, addresses: Vec::new() }
    }

    fn chosen_source(chosen: u32, through: &[(u32, &'static str, u32)]) -> Option<IpAddr> {
        let interfaces = [
            adapter(WIFI, false, false),
            adapter(9, false, false),
            adapter(12, false, true),
            adapter(PROXY, true, true),
        ];
        let routes = FakeRoutes { chosen, through: through.to_vec() };
        choose_route("8.8.8.8:1".parse().unwrap(), &interfaces, &routes).map(|route| route.source)
    }

    #[test]
    fn proxy_adapters_are_recognised_but_vpns_are_not() {
        assert!(is_proxy_adapter("utun8", &[ip("198.18.0.1")]));
        for label in ["{guid} Meta Meta Tunnel", "clash-verge", "FlClash", "Mihomo", "singbox_tun sing-tun Tunnel"] {
            assert!(is_proxy_adapter(label, &[ip("172.19.0.1")]), "{label}");
        }
        for label in ["Tailscale Tunnel", "WireGuard", "Cisco AnyConnect", "utun4", "Metadata NIC", "OpenVPN Wintun"] {
            assert!(!is_proxy_adapter(label, &[ip("100.64.0.1")]), "{label}");
        }
    }

    #[test]
    fn traffic_for_the_proxy_leaves_from_the_best_real_adapter() {
        let both = [(WIFI, "192.168.1.5", 50), (9, "10.0.0.5", 25)];
        assert_eq!(chosen_source(PROXY, &both), Some(ip("10.0.0.5")));
        let with_virtual = [(WIFI, "192.168.1.5", 50), (12, "172.16.0.1", 1), (PROXY, "198.18.0.1", 0)];
        assert_eq!(chosen_source(PROXY, &with_virtual), Some(ip("192.168.1.5")));
    }

    #[test]
    fn other_routes_are_left_to_the_system() {
        let through = [(WIFI, "192.168.1.5", 50)];
        for index in [WIFI, 9, 12, 77] {
            assert_eq!(chosen_source(index, &through), None, "{index}");
        }
        assert_eq!(chosen_source(PROXY, &[]), None, "没有别的网卡可用");
        assert_eq!(chosen_source(PROXY, &[(WIFI, "169.254.3.4", 1)]), None, "没有分配到地址");
    }

    #[test]
    fn local_and_fake_targets_are_not_checked() {
        for text in [
            "127.0.0.1",
            "169.254.1.1",
            "224.0.0.251",
            "255.255.255.255",
            "198.18.0.7",
            "::1",
            "fe80::1",
            "fdfe:dcba:9876::1",
        ] {
            assert!(!is_worth_checking(ip(text)), "{text}");
        }
        for text in ["8.8.8.8", "192.168.50.2", "100.64.0.9", "2400:3200::1"] {
            assert!(is_worth_checking(ip(text)), "{text}");
        }
    }

    #[test]
    fn system_routes_agree_with_the_real_adapters() {
        let interfaces = read_interfaces();
        let target = SocketAddr::from((IPV4_TARGET, 53));
        // 没有联网的电脑上没有线路可查
        let Some(chosen) = SystemRoutes.chosen(target, &interfaces) else { return };
        let Some(interface) = interfaces.iter().find(|interface| interface.index == chosen.index) else {
            panic!("线路指向不存在的网卡 {}", chosen.index);
        };
        assert!(interface.addresses.contains(&chosen.source));
        let same = SystemRoutes.through(target, interface).expect("限定同一块网卡也有线路");
        assert_eq!((same.index, same.source), (chosen.index, chosen.source));
    }

    #[test]
    fn nothing_is_changed_while_no_proxy_is_active() {
        let source = Some(ip("192.168.1.5"));
        IS_ACTIVE.store(false, Ordering::SeqCst);
        assert_eq!(pick_source("8.8.8.8:1".parse().unwrap(), source), source);
        assert_eq!(pick_source("8.8.8.8:1".parse().unwrap(), None), None);
        assert_eq!(real_interfaces(), RealInterfaces::default());
    }
}
