/*!
 * 判断一台设备连不上的原因，并给出对应的提示和解决办法
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use crate::i18n::tr;

/// 连不上的原因。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Cause {
    /// 这台电脑没有联网。
    NoNetwork,
    /// 没有连上任何公共节点或自建中转，无法得知对方是否在线。
    NoRelay,
    /// 对方不在线。
    PeerOffline,
    /// 对方在线但打不通，这台电脑没有登录 Tailscale。
    LocalTailscale,
    /// 对方在线但打不通，对方没有登录 Tailscale。
    PeerTailscale,
    /// 对方在线但打不通，与是否登录 Tailscale 无关或无法判断。
    Blocked,
}

/// 判断原因所需的现状。
#[derive(Clone, Copy, Debug)]
pub struct Facts {
    pub has_network: bool,
    pub has_relay: bool,
    /// 已经通过公共节点和对方通信，只是没有能传画面的线路。
    pub is_peer_online: bool,
    pub has_tailscale: bool,
    /// 对方是否登录了 Tailscale，没有互相记住的设备不会告知。
    pub has_peer_tailscale: Option<bool>,
}

impl Cause {
    pub const ALL: [Cause; 6] = [
        Cause::NoNetwork,
        Cause::NoRelay,
        Cause::PeerOffline,
        Cause::LocalTailscale,
        Cause::PeerTailscale,
        Cause::Blocked,
    ];

    pub fn from_facts(facts: Facts) -> Self {
        if facts.is_peer_online {
            return match facts.has_peer_tailscale {
                Some(_) if !facts.has_tailscale => Cause::LocalTailscale,
                Some(false) => Cause::PeerTailscale,
                _ => Cause::Blocked,
            };
        }
        if !facts.has_network {
            Cause::NoNetwork
        } else if !facts.has_relay {
            Cause::NoRelay
        } else {
            Cause::PeerOffline
        }
    }

    /// 会话已经连上过对方，这时后台还没有对方的状态或状态已过时，不能说对方不在线。
    pub fn after_contact(self) -> Self {
        match self {
            Cause::NoNetwork | Cause::NoRelay | Cause::PeerOffline => Cause::Blocked,
            Cause::LocalTailscale | Cause::PeerTailscale | Cause::Blocked => self,
        }
    }

    /// 后台进程传给界面和会话窗口的代号。
    pub fn code(self) -> &'static str {
        match self {
            Cause::NoNetwork => "no-network",
            Cause::NoRelay => "no-relay",
            Cause::PeerOffline => "peer-offline",
            Cause::LocalTailscale => "local-tailscale",
            Cause::PeerTailscale => "peer-tailscale",
            Cause::Blocked => "blocked",
        }
    }

    pub fn parse(code: &str) -> Option<Self> {
        Self::ALL.into_iter().find(|cause| cause.code() == code)
    }

    /// 设备卡片和工具栏上的短句。
    pub fn title(self) -> &'static str {
        match self {
            Cause::NoNetwork => tr("这台电脑没有联网", "This computer is offline"),
            Cause::NoRelay => tr("没有连上公共节点", "No public node reachable"),
            Cause::PeerOffline => tr("对方不在线", "The other device is offline"),
            Cause::LocalTailscale | Cause::PeerTailscale | Cause::Blocked => {
                tr("两边网络打不通", "The two networks cannot reach each other")
            }
        }
    }

    /// 补充说明和解决办法。
    pub fn advice(self) -> &'static str {
        match self {
            Cause::NoNetwork => tr("请先连上网络，再点重试。", "Connect to a network, then retry."),
            Cause::NoRelay => tr(
                "暂时无法确认对方是否在线。请检查这台电脑的网络；两台电脑登录同一个 Tailscale 账号后，不用公共节点也能连接。",
                "Cannot tell whether the other device is online. Check this computer's network. With both computers signed in to the same Tailscale account, no public node is needed.",
            ),
            Cause::PeerOffline => tr(
                "对方可能没开机、没联网、正在睡眠，或者没有打开本软件。对方上线后，这里会自动显示在线。",
                "It may be off, asleep, without a network, or not running this app. It shows as online here once it is back.",
            ),
            Cause::LocalTailscale => tr(
                "对方在线，但无法直连，这台电脑也没有登录 Tailscale。请在两台电脑的 DeskLink 设置里登录同一个 Tailscale 账号。",
                "It is online but cannot be reached directly, and this computer is not signed in to Tailscale. Sign in to the same Tailscale account in the DeskLink settings on both computers.",
            ),
            Cause::PeerTailscale => tr(
                "对方在线，但无法直连，对方也没有登录 Tailscale。请在两台电脑的 DeskLink 设置里登录同一个 Tailscale 账号。",
                "It is online but cannot be reached directly, and it is not signed in to Tailscale. Sign in to the same Tailscale account in the DeskLink settings on both computers.",
            ),
            Cause::Blocked => tr(
                "对方在线，但无法直连。请换个网络再试，例如手机热点；如果是自己的电脑，请确认两边登录的是同一个 Tailscale 账号。",
                "It is online but cannot be reached directly. Try another network, such as a phone hotspot. For your own computers, check that both use the same Tailscale account.",
            ),
        }
    }

    /// 会话窗口结束时显示的完整提示。
    pub fn message(self) -> String {
        format!("{}{}{}", self.title(), tr("。", ". "), self.advice())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const ONLINE: Facts = Facts {
        has_network: true,
        has_relay: true,
        is_peer_online: true,
        has_tailscale: true,
        has_peer_tailscale: Some(true),
    };

    #[test]
    fn peer_a_session_has_reached_is_never_called_offline() {
        for cause in Cause::ALL {
            let after = cause.after_contact();
            assert_eq!(after.title(), Cause::Blocked.title());
            assert!(after == cause || after == Cause::Blocked);
        }
        assert_eq!(Cause::PeerTailscale.after_contact(), Cause::PeerTailscale);
    }

    #[test]
    fn peer_that_answers_is_never_called_offline() {
        let cause = Cause::from_facts;
        assert_eq!(cause(ONLINE), Cause::Blocked);
        assert_eq!(cause(Facts { has_tailscale: false, ..ONLINE }), Cause::LocalTailscale);
        assert_eq!(cause(Facts { has_peer_tailscale: Some(false), ..ONLINE }), Cause::PeerTailscale);
        let neither = Facts { has_tailscale: false, has_peer_tailscale: Some(false), ..ONLINE };
        assert_eq!(cause(neither), Cause::LocalTailscale);
        let stranger = Facts { has_tailscale: false, has_peer_tailscale: None, ..ONLINE };
        assert_eq!(cause(stranger), Cause::Blocked, "陌生设备不提示登录同一个账号");
    }

    #[test]
    fn silent_peer_is_offline_only_when_this_computer_could_find_it() {
        let silent = Facts { is_peer_online: false, ..ONLINE };
        assert_eq!(Cause::from_facts(silent), Cause::PeerOffline);
        assert_eq!(Cause::from_facts(Facts { has_relay: false, ..silent }), Cause::NoRelay);
        let unplugged = Facts { has_network: false, has_relay: false, ..silent };
        assert_eq!(Cause::from_facts(unplugged), Cause::NoNetwork);
    }

    #[test]
    fn codes_survive_the_trip_between_processes() {
        for cause in Cause::ALL {
            assert_eq!(Cause::parse(cause.code()), Some(cause));
            assert!(!cause.code().contains('\t'));
        }
        assert_eq!(Cause::parse(""), None);
    }
}
