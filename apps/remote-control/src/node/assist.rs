/*!
 * 核对来访设备输入的验证码或固定密码，并管理它们的临时许可
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use iroh::{
    EndpointAddr, RelayMap, RelayMode,
    endpoint::{Builder, ConnectionError, presets},
};
use serde::{Deserialize, Serialize};
use tokio::task::JoinHandle;

use super::devices::{code_addrs, code_find};
use super::hosting::dial_fresh;
use super::pairing::LOCAL_PLATFORM;
use super::*;
use crate::assist::{
    exchange::{self, Answer, GuestExchange, HostExchange, HostState, Invitation, Knock, Parties, Verdict},
    find_id::FindId,
    limiter::Limiter,
    password_file,
    secret::{self, SecretKind, Verifier},
    share::{self, Target},
};
use crate::i18n::tr;

/// 验证码最长使用这么久。
const CODE_LIFE: Duration = Duration::from_secs(24 * 3600);
/// 核对通过后要在这段时间内开始控制，断线后也在这段时间内可以自动重连。
const VISIT_GAP: Duration = Duration::from_secs(120);
/// 被控端完成一次核对的总时限。
const CHECK_LIMIT: Duration = Duration::from_secs(20);
/// 同时进行的核对数量上限，防止占用大量内存。
pub(super) const MAX_CHECKS: usize = 4;
/// 按设备 ID 查找的时限。
const FIND_LIMIT: Duration = Duration::from_secs(20);
/// 登记设备 ID 失败后，等这么久再试。
const LISTEN_RETRY: Duration = Duration::from_secs(10);

/// 当前显示的验证码。
struct LiveCode {
    text: String,
    verifier: Verifier,
    created: Instant,
}

/// 核对通过的来访设备。
struct Visitor {
    kind: SecretKind,
    /// 许可失效的时间，正在控制时为 None
    lapses: Option<Instant>,
}

/// 远程协助的状态，保存在 `St` 里。
#[derive(Default)]
pub(super) struct Assist {
    code: Option<LiveCode>,
    is_creating_code: bool,
    password: Option<Verifier>,
    limiter: Limiter,
    visitors: BTreeMap<EndpointId, Visitor>,
}

/// 被控端在核对通过后告诉控制端的信息。
#[derive(Serialize, Deserialize)]
struct HostInfo {
    device: EndpointId,
    name: String,
    platform: u8,
    form: u8,
    relays: String,
    addrs: Vec<SocketAddr>,
}

impl Assist {
    /// 读取保存的固定密码核对依据。
    pub(super) fn load(device_key: &Path) -> Assist {
        let password = password_file::load(&password_file::password_path(device_key)).unwrap_or_else(|error| {
            log!("assist password: {error:#}");
            None
        });
        Assist { password, ..Assist::default() }
    }

    pub(super) fn is_visitor(&self, device: &EndpointId) -> bool {
        self.visitors.contains_key(device)
    }

    /// 判断来访设备是不是用固定密码进来的。
    pub(super) fn is_password_visitor(&self, device: &EndpointId) -> bool {
        self.visitors.get(device).is_some_and(|visitor| visitor.kind == SecretKind::Password)
    }

    /// 来访设备开始控制，没有许可时返回 false。
    pub(super) fn begin_visit(&mut self, device: &EndpointId) -> bool {
        let Some(visitor) = self.visitors.get_mut(device) else { return false };
        visitor.lapses = None;
        true
    }

    /// 取消一台或全部来访设备的许可；用过验证码的，验证码同时作废。
    pub(super) fn revoke_visits(&mut self, device: Option<EndpointId>) {
        let mut is_code_used = false;
        self.visitors.retain(|id, visitor| {
            let is_kept = device.is_some_and(|only| only != *id);
            is_code_used |= !is_kept && visitor.kind == SecretKind::Code;
            is_kept
        });
        if is_code_used {
            self.code = None;
        }
    }

    /// 获取现在可以使用的核对依据。
    fn active_verifiers(&self, settings: &Settings) -> Vec<Verifier> {
        let mut verifiers = Vec::new();
        if !settings.allow_control {
            return verifiers;
        }
        if let Some(code) = self.code.as_ref().filter(|_| settings.allow_assist) {
            verifiers.push(code.verifier.clone());
        }
        if let Some(password) = self.password.as_ref().filter(|_| settings.allow_password) {
            verifiers.push(password.clone());
        }
        verifiers
    }
}

impl St {
    /// 是否允许别的电脑用验证码或固定密码进来。
    fn is_assist_open(&self) -> bool {
        let settings = &self.settings;
        settings.allow_control && (settings.allow_assist || (settings.allow_password && self.assist.password.is_some()))
    }

    fn is_controlling(&self, device: &EndpointId) -> bool {
        self.hosting.as_ref().is_some_and(|hosting| hosting.id == *device && hosting.uses > 0)
    }
}

impl Shared {
    /// 每秒检查一次：处理过期的许可，按需更换验证码。返回界面是否需要刷新。
    pub(super) fn check_assist(self: &Arc<Self>, st: &mut St) -> bool {
        let now = Instant::now();
        let mut lapsed = Vec::new();
        for (id, visitor) in &st.assist.visitors {
            if visitor.lapses.is_some_and(|deadline| now >= deadline) {
                lapsed.push(*id);
            }
        }
        for id in &lapsed {
            log!("{} did not come back: its permission is over", id.fmt_short());
            st.assist.revoke_visits(Some(*id));
        }
        let is_needed = st.settings.allow_control && st.settings.allow_assist;
        let is_stale = st.assist.code.as_ref().is_some_and(|code| !is_needed || code.created.elapsed() >= CODE_LIFE);
        if is_stale {
            st.assist.code = None;
        }
        if is_needed && st.assist.code.is_none() {
            self.create_code(st);
        }
        is_stale || !lapsed.is_empty()
    }

    /// 在后台生成新验证码，生成期间没有验证码可用。
    fn create_code(self: &Arc<Self>, st: &mut St) {
        st.assist.code = None;
        if std::mem::replace(&mut st.assist.is_creating_code, true) {
            return;
        }
        let node = self.clone();
        self.rt.spawn_blocking(move || {
            let created = secret::create_code()
                .and_then(|text| Verifier::create(SecretKind::Code, &text).map(|verifier| (text, verifier)));
            let mut st = node.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
            st.assist.is_creating_code = false;
            match created {
                Ok((text, verifier)) if st.settings.allow_assist => {
                    st.assist.code = Some(LiveCode { text, verifier, created: Instant::now() });
                }
                Ok(_) => {}
                Err(error) => log!("create a verification code: {error:#}"),
            }
            drop(st);
            node.changed();
        });
    }

    /// 一次控制结束：正常离开就取消许可，断线则保留一段时间供重连。
    pub(super) fn finish_visit(&self, device: EndpointId, reason: Option<&ConnectionError>) {
        let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        if st.is_controlling(&device) {
            return;
        }
        if has_left(reason) {
            st.assist.revoke_visits(Some(device));
        } else if let Some(visitor) = st.assist.visitors.get_mut(&device) {
            visitor.lapses = Some(Instant::now() + VISIT_GAP);
        }
    }

    /// 取消用某一种密码进来的所有许可，并断开正在进行的控制。
    fn end_visits(&self, kind: SecretKind) {
        let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        let mut controlling = None;
        let own = &st.store;
        for (id, visitor) in &st.assist.visitors {
            let is_own_device = own.get(id).is_some_and(|device| device.auto_accept);
            if visitor.kind == kind && !is_own_device && st.is_controlling(id) {
                controlling = Some(*id);
            }
        }
        st.assist.visitors.retain(|_, visitor| visitor.kind != kind);
        if let Some(id) = controlling {
            self.disconnect_hosted_device(st, id);
        }
    }

    /// 核对一台来访设备。`local` 是对方拨的地址，可能是本机设备公钥或设备 ID 算出的公钥。
    async fn check_visitor(self: &Arc<Self>, connection: &Connection, local: EndpointId) -> Result<()> {
        let (mut send, mut receive) = connection.accept_bi().await?;
        let knock: Knock = exchange::read_frame(&mut receive).await?;
        let device = ident::identify(connection.remote_id(), &knock.proof)?;
        anyhow::ensure!(device != self.me, "this computer called itself");
        let (state, wait_secs, verifiers) = {
            let st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
            let verifiers = st.assist.active_verifiers(&st.settings);
            let pause = st.assist.limiter.remaining_pause(Instant::now());
            let state = match pause {
                _ if verifiers.is_empty() => HostState::Off,
                Some(_) => HostState::Paused,
                None => HostState::Ready,
            };
            (state, pause.map_or(0, |left| left.as_secs().max(1)), verifiers)
        };
        let parties = Parties { guest: *connection.remote_id().as_bytes(), host: *local.as_bytes() };
        let is_ready = state == HostState::Ready;
        let (exchange, offers) = HostExchange::start(if is_ready { &verifiers } else { &[] }, &parties);
        exchange::write_frame(&mut send, &Invitation { state, wait_secs, offers }).await?;
        if !is_ready {
            log!("{} asked to come in: {state:?}", device.fmt_short());
            send.finish()?;
            return Ok(());
        }
        let answers: Vec<Answer> = exchange::read_frame(&mut receive).await?;
        let node = self.clone();
        let verdict =
            tokio::task::spawn_blocking(move || node.judge_visitor(exchange, &answers, &verifiers, device, &knock))
                .await??;
        exchange::write_frame(&mut send, &verdict).await?;
        send.finish()?;
        Ok(())
    }

    /// 判断对方的回答，通过时登记临时许可。
    fn judge_visitor(
        &self,
        exchange: HostExchange,
        answers: &[Answer],
        offered: &[Verifier],
        device: EndpointId,
        knock: &Knock,
    ) -> Result<Verdict> {
        let addrs = code_addrs(&self.ep());
        let now = Instant::now();
        let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        // 另一台设备可能刚在这期间用完了次数。
        if let Some(left) = st.assist.limiter.remaining_pause(now) {
            return Ok(Verdict { accepted: None, tries_left: 0, wait_secs: left.as_secs().max(1) });
        }
        if answers.is_empty() {
            return Ok(Verdict { accepted: None, tries_left: st.assist.limiter.tries_left(), wait_secs: 0 });
        }
        // 核对期间换掉的验证码或密码不再有效。
        let current = st.assist.active_verifiers(&st.settings);
        let passed = exchange
            .check(answers)
            .filter(|shared| offered.iter().any(|verifier| verifier.kind == shared.kind && current.contains(verifier)));
        let Some(shared) = passed else {
            let pause = st.assist.limiter.record_failure(now);
            let tries_left = if pause.is_some() { 0 } else { st.assist.limiter.tries_left() };
            log!("{} brought a wrong code or password, {tries_left} tries left", device.fmt_short());
            return Ok(Verdict { accepted: None, tries_left, wait_secs: pause.map_or(0, |left| left.as_secs()) });
        };
        // 固定密码开着时，验证码通过不清零，否则拿到过验证码的人可以一直猜固定密码。
        if shared.kind == SecretKind::Password || current.iter().all(|verifier| verifier.kind == SecretKind::Code) {
            st.assist.limiter.record_success();
        }
        let lapses = (!st.is_controlling(&device)).then(|| now + VISIT_GAP);
        st.assist.visitors.insert(device, Visitor { kind: shared.kind, lapses });
        let name = clean(&knock.name);
        let peer = st.peers.entry(device).or_insert_with(Peer::new);
        peer.met = Some(Met::Code);
        peer.platform = knock.platform;
        if !name.is_empty() {
            peer.name = name;
        }
        let shown = self.shown_name(&st, &device);
        log!("{} ({shown}) may control this computer now: right {:?}", device.fmt_short(), shared.kind);
        let info = HostInfo {
            device: self.me,
            name: st.settings.shown_name(),
            platform: LOCAL_PLATFORM,
            form: discovery::local_device_form(),
            relays: url_list(&self.home_list(&st)),
            addrs,
        };
        drop(st);
        self.changed();
        Ok(Verdict { accepted: Some(shared.accept(serde_json::to_string(&info)?)), tries_left: 0, wait_secs: 0 })
    }

    /// 用验证码或固定密码进入另一台电脑，返回对方的信息和用的是哪一种。
    async fn visit(self: &Arc<Self>, target: &str, typed: &str) -> Result<(HostInfo, SecretKind)> {
        let target = match target.trim().parse::<EndpointId>() {
            Ok(device) => VisitTarget::Device(device),
            Err(_) => match share::parse_text(target).map(|shared| shared.target) {
                Some(Target::Address(address)) => VisitTarget::Address(address),
                Some(Target::Id(id)) => VisitTarget::Id(id),
                None => bail!("{}", tr("没有找到设备 ID 或地址", "No device ID or address found")),
            },
        };
        let (info, kind) = match target {
            VisitTarget::Id(id) => self.visit_by_id(id, typed).await?,
            VisitTarget::Device(device) if self.is_known(&device) => self.visit_by_address(device, None, typed).await?,
            VisitTarget::Device(device) => {
                let (info, kind) = self.visit_by_id(FindId::of_device(&device), typed).await?;
                anyhow::ensure!(info.device == device, "the host named another device");
                (info, kind)
            }
            VisitTarget::Address(address) => self.visit_by_address(address.device, Some(address), typed).await?,
        };
        self.remember_host(&info);
        Ok((info, kind))
    }

    /// 判断本次运行中是否有这台电脑的地址，重启后的最近连接没有。
    fn is_known(&self, device: &EndpointId) -> bool {
        self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).peers.contains_key(device)
    }

    async fn visit_by_id(self: &Arc<Self>, id: FindId, typed: &str) -> Result<(HostInfo, SecretKind)> {
        if id == FindId::of_device(&self.me) {
            bail!("{}", own_device_text());
        }
        if !self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).settings.public_relays {
            bail!(
                "{}",
                tr(
                    "用设备 ID 连接需要公共节点，请先在设置里打开",
                    "Connecting by device ID needs the public nodes; turn them on in Settings first",
                )
            );
        }
        let caller = relay_only().bind().await?;
        let host = id.address_key().public();
        let mut address = EndpointAddr::new(host);
        for relay in net::public_relays() {
            address = address.with_relay_url(relay);
        }
        let result = async {
            let found = tokio::time::timeout(FIND_LIMIT, caller.connect(address, exchange::ALPN)).await;
            let Ok(Ok(connection)) = found else {
                bail!(
                    "{}",
                    tr(
                        "没有找到这台电脑：请核对设备 ID，并确认对方已打开 DeskLink 且能上网",
                        "This computer was not found: check the device ID, and that DeskLink is open and online there",
                    )
                );
            };
            self.enter(&connection, caller.id(), ident::issue(&self.secret, caller.id()), typed).await
        }
        .await;
        let _ = tokio::time::timeout(Duration::from_secs(1), caller.close()).await;
        result
    }

    async fn visit_by_address(
        self: &Arc<Self>,
        device: EndpointId,
        address: Option<ConnCode>,
        typed: &str,
    ) -> Result<(HostInfo, SecretKind)> {
        if device == self.me {
            bail!("{}", own_device_text());
        }
        let is_new = {
            let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
            let is_new = !st.peers.contains_key(&device);
            let peer = st.peers.entry(device).or_insert_with(Peer::new);
            if let Some(address) = address {
                match address.find {
                    Find::Relay(relays) => peer.home = relays,
                    Find::Public(number) => peer.home = net::public_relay(number).into_iter().collect(),
                    Find::Nowhere => {}
                }
                peer.code_addrs = address.addrs;
            }
            is_new
        };
        let result = async {
            let connection = dial_fresh(self, device, exchange::ALPN).await?;
            let (info, kind) = self.enter(&connection, self.me, String::new(), typed).await?;
            anyhow::ensure!(info.device == device, "the host named another device");
            Ok((info, kind))
        }
        .await;
        if result.is_err() && is_new {
            let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
            if st.peers.get(&device).is_some_and(|peer| peer.met.is_none() && !peer.running) {
                st.peers.remove(&device);
            }
        }
        result
    }

    /// 在已建立的连接上核对，并确认对方也知道同一个密码。
    async fn enter(
        &self,
        connection: &Connection,
        local: EndpointId,
        proof: String,
        typed: &str,
    ) -> Result<(HostInfo, SecretKind)> {
        let parties = Parties { guest: *local.as_bytes(), host: *connection.remote_id().as_bytes() };
        let name = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).settings.shown_name();
        let checked = tokio::time::timeout(CHECK_LIMIT, async {
            let (mut send, mut receive) = connection.open_bi().await?;
            exchange::write_frame(&mut send, &Knock { proof, name, platform: LOCAL_PLATFORM }).await?;
            let invitation: Invitation = exchange::read_frame(&mut receive).await?;
            match invitation.state {
                HostState::Ready => {}
                HostState::Off => bail!("{}", tr("对方没有打开允许协助", "Remote assistance is off on that computer")),
                HostState::Paused => bail!("{}", pause_text(invitation.wait_secs)),
            }
            let typed = typed.to_owned();
            let answered =
                tokio::task::spawn_blocking(move || GuestExchange::answer(&invitation.offers, &typed, &parties))
                    .await??;
            let Some((exchange, answers)) = answered else {
                bail!("{}", format_text());
            };
            exchange::write_frame(&mut send, &answers).await?;
            let verdict: Verdict = exchange::read_frame(&mut receive).await?;
            let Some(accepted) = verdict.accepted else {
                if verdict.wait_secs > 0 {
                    bail!("{}", pause_text(verdict.wait_secs));
                }
                bail!("{}{}", crate::assist::WRONG_SECRET, wrong_text(verdict.tries_left));
            };
            if !exchange.is_genuine(&accepted) {
                bail!(
                    "{}",
                    tr(
                        "对方电脑没有通过身份核对，已停止连接",
                        "That computer could not prove who it is, so the connection was stopped",
                    )
                );
            }
            Ok((serde_json::from_str(&accepted.host_info)?, accepted.kind))
        })
        .await;
        connection.close(0u32.into(), b"done");
        checked.unwrap_or_else(|_| {
            Err(anyhow!(
                "{}",
                tr("对方没有及时回应，请再试一次", "The other computer did not answer in time; try again")
            ))
        })
    }

    /// 登记核对通过的电脑，会话窗口随后按这里的地址连接。
    fn remember_host(self: &Arc<Self>, info: &HostInfo) {
        let mut st = self.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        if st.store.is_forgotten(&info.device) {
            st.store.remove(&info.device);
            self.save(&mut st);
        }
        let peer = st.peers.entry(info.device).or_insert_with(Peer::new);
        peer.met = Some(Met::Code);
        peer.name = clean(&info.name);
        peer.platform = info.platform;
        peer.form = proto::normalize_form(info.platform, info.form);
        peer.code_addrs = info.addrs.iter().copied().take(rc_ident::conn_code::MAX_ADDRS).collect();
        let relays = relay_urls(&info.relays);
        if !relays.is_empty() {
            peer.home = relays;
        }
        self.ensure(&mut st, info.device);
    }
}

/// 控制端要去的电脑。
enum VisitTarget {
    Device(EndpointId),
    Address(ConnCode),
    Id(FindId),
}

impl Node {
    /// 处理 `visit` 命令，最长等待约 40 秒。
    pub(super) fn visit(&self, target: &str, typed: &str) -> Result<String> {
        if SecretKind::ALL.iter().all(|kind| kind.normalize(typed).is_none()) {
            bail!("{}", format_text());
        }
        let (info, kind) = self.sh.rt.block_on(self.sh.visit(target, typed))?;
        let kind = if kind == SecretKind::Code { "code" } else { "password" };
        Ok(format!("{}\t{kind}\t{}", info.device, clean(&info.name)))
    }

    /// 立即更换验证码，已经连上的协助不受影响。
    pub(super) fn renew_code(&self) -> Result<String> {
        let mut st = self.sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        if !(st.settings.allow_control && st.settings.allow_assist) {
            bail!("{}", tr("请先打开允许协助", "Turn on remote assistance first"));
        }
        self.sh.create_code(&mut st);
        Ok(String::new())
    }

    /// 保存固定密码并打开开关，用旧密码进来的控制立即断开。
    pub(super) fn save_password(&self, typed: &str) -> Result<String> {
        let password = secret::check_password(typed).map_err(|problem| anyhow!("{}", problem.text()))?;
        let verifier = Verifier::create(SecretKind::Password, password)?;
        password_file::save(&password_file::password_path(&self.sh.opts.key), &verifier)?;
        self.sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).assist.password = Some(verifier);
        self.settings(|settings| settings.allow_password = true);
        self.sh.end_visits(SecretKind::Password);
        log!("the fixed password was changed");
        Ok(String::new())
    }

    pub(super) fn set_allow_password(&self, on: bool) -> Result<String> {
        if on && self.sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).assist.password.is_none() {
            bail!("{}", tr("请先设置固定密码", "Set a fixed password first"));
        }
        let answer = self.settings(|settings| settings.allow_password = on);
        if !on {
            self.sh.end_visits(SecretKind::Password);
        }
        Ok(answer)
    }

    pub(super) fn set_allow_assist(&self, on: bool) -> String {
        let answer = self.settings(|settings| settings.allow_assist = on);
        if !on {
            self.sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).assist.code = None;
            self.sh.end_visits(SecretKind::Code);
        }
        answer
    }

    /// 获取分享用的地址，里面没有任何密码。
    pub(super) fn share_address(&self) -> String {
        let addrs = code_addrs(&self.sh.ep());
        let st = self.sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        ConnCode { device: self.sh.me, token: [0; 8], find: code_find(self.sh.home_list(&st)), addrs }.encode()
    }

    /// 组装界面需要的一行：开关、验证码、设备 ID、固定密码和暂停的剩余秒数。
    pub(super) fn assist_line(&self, st: &St) -> String {
        let settings = &st.settings;
        let code = st.assist.code.as_ref().map_or("", |code| code.text.as_str());
        let id = if settings.public_relays { FindId::of_device(&self.sh.me).to_string() } else { String::new() };
        let pause = st.assist.limiter.remaining_pause(Instant::now()).map_or(0, |left| left.as_secs().max(1));
        format!(
            "assist\t{}\t{code}\t{id}\t{}\t{}\t{pause}\n",
            settings.allow_assist as u8,
            settings.allow_password as u8,
            st.assist.password.is_some() as u8,
        )
    }
}

/// 处理一条核对连接。
pub(super) async fn serve_assist(sh: Arc<Shared>, connection: Connection, local: EndpointId) {
    let Ok(permit) = sh.checks.try_acquire() else {
        return connection.close(net::CLOSE_BUSY.into(), b"too many checks");
    };
    let remote = connection.remote_id();
    match tokio::time::timeout(CHECK_LIMIT, sh.check_visitor(&connection, local)).await {
        Ok(Ok(())) => {
            drop(permit);
            // 等控制端读完结果后由它关闭。
            let _ = tokio::time::timeout(Duration::from_secs(5), connection.closed()).await;
        }
        Ok(Err(error)) => log!("check of {}: {error:#}", remote.fmt_short()),
        Err(_) => log!("check of {}: timed out", remote.fmt_short()),
    }
    connection.close(0u32.into(), b"done");
}

/// 允许协助时在公共节点上登记设备 ID，关闭时取消登记。
pub(super) async fn find_id_loop(sh: Arc<Shared>) {
    let mut listening: Option<(Endpoint, JoinHandle<()>)> = None;
    loop {
        let is_wanted = !sh.is_stopped() && {
            let st = sh.st.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
            st.settings.public_relays && st.is_assist_open()
        };
        let mut pause = Duration::from_secs(1);
        match (is_wanted, listening.take()) {
            (true, None) => match listen_by_id(&sh).await {
                Ok(opened) => listening = Some(opened),
                Err(error) => {
                    log!("register the device ID: {error:#}");
                    pause = LISTEN_RETRY;
                }
            },
            (false, Some((endpoint, task))) => {
                task.abort();
                let _ = tokio::time::timeout(Duration::from_secs(2), endpoint.close()).await;
            }
            (_, unchanged) => listening = unchanged,
        }
        if sh.is_stopped() {
            return;
        }
        tokio::time::sleep(pause).await;
    }
}

async fn listen_by_id(sh: &Arc<Shared>) -> Result<(Endpoint, JoinHandle<()>)> {
    let key = FindId::of_device(&sh.me).address_key();
    let endpoint = relay_only().secret_key(key).alpns(vec![exchange::ALPN.to_vec()]).bind().await?;
    let node = sh.clone();
    let accepting = endpoint.clone();
    let task = tokio::spawn(async move {
        while let Some(incoming) = accepting.accept().await {
            let node = node.clone();
            let local = accepting.id();
            tokio::spawn(async move {
                match tokio::time::timeout(CHECK_LIMIT, incoming).await {
                    Ok(Ok(connection)) => serve_assist(node, connection, local).await,
                    Ok(Err(error)) => log!("a call to the device ID failed: {error:#}"),
                    Err(_) => {}
                }
            });
        }
    });
    Ok((endpoint, task))
}

/// 设备 ID 只通过公共节点查找，不暴露本机 IP。
fn relay_only() -> Builder {
    Endpoint::builder(presets::Minimal)
        .dns_resolver(rc_net::dns::build_resolver())
        .relay_mode(RelayMode::Custom(RelayMap::from_iter(net::public_relays())))
        .clear_ip_transports()
}

/// 控制端主动离开时用 "bye" 关闭，其余的关闭原因后面都可能跟着重连。
fn has_left(reason: Option<&ConnectionError>) -> bool {
    matches!(reason, Some(ConnectionError::ApplicationClosed(close)) if close.reason.as_ref() == b"bye")
}

fn own_device_text() -> &'static str {
    tr("这是本机，请输入另一台电脑的设备 ID 或地址", "This is this computer; enter the ID or address of another one")
}

fn format_text() -> &'static str {
    tr(
        "验证码是 8 位字母和数字，固定密码至少 8 位",
        "A code has 8 letters and digits; a fixed password has at least 8 characters",
    )
}

fn pause_text(wait_secs: u64) -> String {
    let minutes = wait_secs.div_ceil(60).max(1);
    if crate::i18n::is_en() {
        format!("Too many wrong tries: that computer accepts codes and passwords again in {minutes} min")
    } else {
        format!("输错次数太多，对方已暂停核对，请 {minutes} 分钟后再试")
    }
}

fn wrong_text(tries_left: u32) -> String {
    if crate::i18n::is_en() {
        format!("Wrong code or password, {tries_left} tries left")
    } else {
        format!("验证码或密码不对，还可以试 {tries_left} 次")
    }
}
