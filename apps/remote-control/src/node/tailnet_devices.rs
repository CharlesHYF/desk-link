/*!
 * 登录内置 Tailscale 后，把同一账号的其他电脑自动加进 "我的设备"
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use super::{relay::relays_of, *};
use crate::tailnet::{self, Identity};

impl Shared {
    /// 把本机的身份和不再自动添加的设备告诉后台程序，内容没有变化时不发送。
    pub(super) fn tell_tailnet(&self, st: &St) {
        let Some(tailnet) = self.tailnet.get() else { return };
        tailnet.set_identity(Identity {
            device_id: self.me.to_string(),
            device_name: st.settings.shown_name(),
            blocked: st.settings.tailnet_blocked.iter().map(ToString::to_string).collect(),
        });
    }

    /// 处理后台程序认出的电脑，没有认出的跳过。
    pub(super) fn add_tailnet_devices(self: &Arc<Self>, peers: &[tailnet::Peer]) {
        // 状态从后台程序的读取线程送来，添加设备时要启动异步任务
        let _runtime = self.rt.enter();
        let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        for peer in peers {
            let (Ok(id), Ok(ip)) = (peer.device_id.parse(), peer.address.parse()) else { continue };
            self.add_tailnet_device(&mut st, id, &peer.device_name, SocketAddr::new(ip, net::NODE_UDP_PORT));
        }
    }

    /// 不在列表里的加进去，已经在列表里的只更新 Tailscale 地址。
    fn add_tailnet_device(self: &Arc<Self>, st: &mut St, id: EndpointId, name: &str, addr: SocketAddr) {
        let is_deleted = st.store.is_forgotten(&id) || st.settings.tailnet_blocked.contains(&id);
        if id == self.me || self.is_stopped() || is_deleted {
            return;
        }
        let is_new = st.store.get(&id).is_none();
        let device = st.store.add(id);
        let has_moved = net::remember_tailnet_addr(&mut device.addrs, addr);
        if !is_new {
            if has_moved {
                self.save(st);
            }
            return;
        }
        device.name = clean(name);
        let shown = if device.name.is_empty() { id.fmt_short().to_string() } else { device.name.clone() };
        self.befriend(st, id, false);
        let text = if crate::i18n::is_en() {
            format!("\"{shown}\" uses the same Tailscale account and is now one of your devices")
        } else {
            format!("找到登录同一账号的 \"{shown}\"，已添加到我的设备")
        };
        self.notice(st, text);
    }

    /// 用户删除的电脑不再自动添加，没有登录时不用记。
    pub(super) fn block_tailnet_device(self: &Arc<Self>, st: &mut St, id: EndpointId) {
        if st.settings.builtin_tailscale && !st.settings.tailnet_blocked.contains(&id) {
            let before = relays_of(&st.settings, &st.relay_active);
            st.settings.tailnet_blocked.push(id);
            self.settings_changed(st, before);
        }
    }

    /// 手动添加的电脑可以再次自动出现。
    pub(super) fn unblock_tailnet_device(self: &Arc<Self>, st: &mut St, id: EndpointId) {
        if st.settings.tailnet_blocked.contains(&id) {
            let before = relays_of(&st.settings, &st.relay_active);
            st.settings.tailnet_blocked.retain(|blocked| *blocked != id);
            self.settings_changed(st, before);
        }
    }

    /// 对方删除了本机，忘掉它的身份，避免马上又加回来。
    pub(super) fn forget_tailnet_device(&self, id: EndpointId) {
        if let Some(tailnet) = self.tailnet.get() {
            tailnet.forget_device(&id.to_string());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn found(n: u8, address: &str) -> (EndpointId, tailnet::Peer) {
        let id = iroh::SecretKey::from_bytes(&[n; 32]).public();
        let peer = tailnet::Peer {
            address: address.to_owned(),
            is_online: true,
            device_id: id.to_string(),
            device_name: "书房".to_owned(),
            ..tailnet::Peer::default()
        };
        (id, peer)
    }

    #[test]
    fn computers_of_the_same_account_are_added_until_deleted() {
        let folder = std::env::temp_dir().join(format!("rc-tailnet-devices-{}", std::process::id()));
        std::fs::create_dir_all(&folder).unwrap();
        std::fs::write(folder.join("settings.txt"), "public_relays=0\nlan_visible=0\nbuiltin_tailscale=1\n").unwrap();
        let mut options = test_options();
        options.key = folder.join("device.key");
        options.lan = false;
        let runtime = tokio::runtime::Builder::new_multi_thread().worker_threads(1).enable_all().build().unwrap();
        let node = runtime.block_on(Node::start(options)).unwrap();
        let _runtime = runtime.enter();
        let sh = &node.sh;
        let listed = |id: &EndpointId| sh.st.lock().unwrap().store.get(id).cloned();

        let (id, mut peer) = found(41, "100.64.0.7");
        sh.add_tailnet_devices(&[tailnet::Peer { device_id: String::new(), ..peer.clone() }, peer.clone()]);
        let device = listed(&id).unwrap();
        assert_eq!((device.name.as_str(), device.auto_accept, device.tell), ("书房", true, false));
        assert_eq!(device.addrs, [format!("100.64.0.7:{}", net::NODE_UDP_PORT).parse::<SocketAddr>().unwrap()]);

        // 已经在列表里的只换地址，用户改过的名称不动
        assert!(node.request(&format!("rename\t{id}\t工作室")).starts_with("ok"));
        peer.address = "100.64.0.8".to_owned();
        sh.add_tailnet_devices(std::slice::from_ref(&peer));
        let device = listed(&id).unwrap();
        assert_eq!(device.name, "工作室");
        assert_eq!(device.addrs, [format!("100.64.0.8:{}", net::NODE_UDP_PORT).parse::<SocketAddr>().unwrap()]);

        assert!(sh.drop_guest(id, "deleted").unwrap());
        sh.st.lock().unwrap().store.remove(&id);
        sh.add_tailnet_devices(std::slice::from_ref(&peer));
        assert!(listed(&id).is_none(), "删除后不再自动添加");
        let saved = std::fs::read_to_string(folder.join("settings.txt")).unwrap();
        assert!(saved.contains(&format!("tailnet_blocked={id}")), "{saved}");

        sh.unblock_tailnet_device(&mut sh.st.lock().unwrap(), id);
        sh.add_tailnet_devices(std::slice::from_ref(&peer));
        assert!(listed(&id).is_some());

        let (own_id, own) = (sh.me, tailnet::Peer { device_id: sh.me.to_string(), ..peer });
        sh.add_tailnet_devices(&[own]);
        assert!(listed(&own_id).is_none());
        runtime.block_on(node.stop());
        let _ = std::fs::remove_dir_all(folder);
    }
}
