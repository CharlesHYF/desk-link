/*!
 * 管理内置 Tailscale 的后台程序：启动、登录、读取状态、给本机的网络端点发凭据
 * 创建日期：2026-12-23
 * 修改日期：2026-12-25
 */

use std::{
    io::{BufRead, BufReader, Write},
    net::SocketAddrV4,
    path::PathBuf,
    process::{Child, ChildStderr, ChildStdin, Command, Stdio},
    sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError},
    time::{Duration, Instant},
};

use anyhow::{Context, Result, anyhow, bail};
use rc_net::tunnel::Ticket;
use serde::{Deserialize, Serialize};

use crate::{i18n::tr, log};

/// 后台程序的文件名，和主程序放在同一个目录。
pub const PROGRAM: &str = if cfg!(windows) { "tailnet-helper.exe" } else { "tailnet-helper" };

/// 后台程序异常退出后，重新启动前的最短和最长等待。
const RESTART_WAIT_MIN: Duration = Duration::from_secs(1);
const RESTART_WAIT_MAX: Duration = Duration::from_secs(60);

/// 运行超过这个时间再退出，重新启动的等待从最短开始算。
const STABLE_AFTER: Duration = Duration::from_secs(60);

/// 停止时等它自己退出的上限，超过就结束进程。
const EXIT_LIMIT: Duration = Duration::from_secs(3);

/// 启动后台程序需要的参数。
#[derive(Clone, Debug)]
pub struct Options {
    /// 保存登录信息的目录。
    pub state_dir: PathBuf,
    /// 在 Tailscale 里显示的设备名。
    pub hostname: String,
    /// 常驻节点使用的端口。
    pub node_port: u16,
}

/// 同一 Tailscale 网络里的一台设备。
#[derive(Clone, Debug, Default, Deserialize, PartialEq, Eq)]
pub struct Peer {
    pub name: String,
    pub address: String,
    pub is_online: bool,
    #[serde(default)]
    pub route: String,
    /// 同一账号里装了 DeskLink 的电脑才有，是十六进制的设备公钥。
    #[serde(default)]
    pub device_id: String,
    #[serde(default)]
    pub device_name: String,
}

/// 告诉同一账号其他电脑的本机身份，以及不再自动添加的设备。
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Identity {
    pub device_id: String,
    pub device_name: String,
    pub blocked: Vec<String>,
}

/// 代理软件接管默认网卡时要改用的网卡编号，0 表示由 Tailscale 自己决定。
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct RealInterfaces {
    pub ipv4: u32,
    pub ipv6: u32,
}

/// 后台程序报告的状态。
#[derive(Clone, Debug, Default, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Status {
    /// Tailscale 自己的状态名，例如 `NeedsLogin`、`Starting`、`Running`，没有运行时为空。
    pub state: String,
    pub login_url: String,
    pub address: String,
    pub account: String,
    pub key_expiry: String,
    /// 影响连接的问题代号，见 `describe_problem`。
    pub problem: String,
    /// 英文原因，只写进日志。
    pub problem_detail: String,
    pub peers: Vec<Peer>,
}

/// 问题代号对应的说明，没有问题时为空。
pub fn describe_problem(problem: &str) -> &'static str {
    match problem {
        "" => "",
        "network-status" => tr("本机没有联网", "This computer is offline"),
        "login-state" => tr("连不上 Tailscale 的登录服务器", "Tailscale's sign-in server cannot be reached"),
        "no-derp-home" | "no-derp-connection" => {
            tr("连不上 Tailscale 的中转服务器", "Tailscale's relay servers cannot be reached")
        }
        PROBLEM_COMMAND => tr("登录请求没有发出去，请重试", "The sign-in request failed; try again"),
        _ => tr("Tailscale 的网络连接有问题", "Tailscale has a network problem"),
    }
}

/// 后台程序没有执行成功一条命令，下一次状态变化时清除。
const PROBLEM_COMMAND: &str = "command";

/// 后台程序写到标准输出的一行。
#[derive(Deserialize)]
#[serde(tag = "event", rename_all = "lowercase")]
enum Event {
    Ready { address: SocketAddrV4 },
    Status(Status),
    Error { command: String, message: String },
}

/// 发给后台程序的一行命令。
#[derive(Default, Serialize)]
struct Request<'a> {
    command: &'a str,
    #[serde(skip_serializing_if = "String::is_empty")]
    token: String,
    #[serde(skip_serializing_if = "is_zero")]
    port: u16,
    #[serde(skip_serializing_if = "str::is_empty")]
    device_id: &'a str,
    #[serde(skip_serializing_if = "str::is_empty")]
    device_name: &'a str,
    #[serde(skip_serializing_if = "<[String]>::is_empty")]
    blocked: &'a [String],
    #[serde(skip_serializing_if = "Option::is_none")]
    ipv4: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    ipv6: Option<u32>,
}

impl<'a> Request<'a> {
    fn plain(command: &'a str) -> Self {
        Self { command, ..Self::default() }
    }

    fn identity(identity: &'a Identity) -> Self {
        Self {
            command: "identity",
            device_id: &identity.device_id,
            device_name: short_name(&identity.device_name),
            blocked: &identity.blocked,
            ..Self::default()
        }
    }

    fn interfaces(real: RealInterfaces) -> Self {
        Self { command: "interfaces", ipv4: Some(real.ipv4), ipv6: Some(real.ipv6), ..Self::default() }
    }
}

/// 后台程序限制了名称的长度，太长时截短。
fn short_name(name: &str) -> &str {
    const MAX_NAME_SIZE: usize = 200;
    &name[..name.floor_char_boundary(MAX_NAME_SIZE)]
}

fn is_zero(port: &u16) -> bool {
    *port == 0
}

#[derive(Default)]
struct Inner {
    is_wanted: bool,
    is_closed: bool,
    stdin: Option<ChildStdin>,
    /// 后台程序的本机端口，启动好以后才有。
    program: Option<SocketAddrV4>,
    node_ticket: Option<Ticket>,
    identity: Identity,
    real_interfaces: RealInterfaces,
    status: Status,
}

struct Shared {
    options: Options,
    inner: Mutex<Inner>,
    changed: Condvar,
    notify: Box<dyn Fn() + Send + Sync>,
}

/// 内置 Tailscale，复制的是同一个后台程序的句柄。
#[derive(Clone)]
pub struct Tailnet {
    shared: Arc<Shared>,
}

impl Tailnet {
    /// 开始管理后台程序，`is_wanted` 为真时立即启动它。`notify` 在状态变化时调用。
    pub fn new(options: Options, is_wanted: bool, notify: impl Fn() + Send + Sync + 'static) -> Self {
        let shared = Arc::new(Shared {
            options,
            inner: Mutex::new(Inner { is_wanted, ..Inner::default() }),
            changed: Condvar::new(),
            notify: Box::new(notify),
        });
        let worker = shared.clone();
        let spawned = std::thread::Builder::new().name("tailnet".into()).spawn(move || worker.supervise());
        if let Err(e) = spawned {
            log!("tailnet: thread: {e}");
        }
        Self { shared }
    }

    /// 安装包里有没有后台程序。
    pub fn is_available() -> bool {
        program_path().is_file()
    }

    pub fn status(&self) -> Status {
        self.shared.lock().status.clone()
    }

    /// 启动后台程序并申请登录链接，链接随后出现在状态里。
    pub fn login(&self) -> Result<()> {
        if !Self::is_available() {
            bail!("{} is missing", program_path().display());
        }
        let mut inner = self.shared.lock();
        inner.is_wanted = true;
        // 后台程序启动时没有登录就会自己申请链接，再申请一次会让已有的登录失效
        if inner.program.is_some() {
            inner.send(&Request::plain("login"))?;
        }
        self.shared.changed.notify_all();
        Ok(())
    }

    /// 退出账号，删除本机的登录信息，并停止后台程序。
    pub fn logout(&self) -> Result<()> {
        let mut inner = self.shared.lock();
        inner.is_wanted = false;
        let sent = match inner.program {
            Some(_) => inner.send(&Request::plain("logout")),
            None => Ok(()),
        };
        // 标准输入关闭后，它会先执行完已经收到的命令再退出
        inner.stdin = None;
        self.shared.changed.notify_all();
        sent
    }

    /// 更新本机身份，内容没有变化时不发送。
    pub fn set_identity(&self, identity: Identity) {
        let mut inner = self.shared.lock();
        if inner.identity == identity {
            return;
        }
        inner.identity = identity;
        inner.send_identity();
    }

    /// 更新要改用的网卡，没有变化时不发送。只有 Windows 需要。
    #[cfg_attr(not(win_mac_desktop), allow(dead_code))]
    pub fn set_real_interfaces(&self, real: RealInterfaces) {
        let mut inner = self.shared.lock();
        if inner.real_interfaces == real {
            return;
        }
        inner.real_interfaces = real;
        inner.send_real_interfaces();
    }

    /// 忘掉一台设备的身份，它仍然愿意回答时会重新出现在状态里。
    pub fn forget_device(&self, device_id: &str) {
        let mut inner = self.shared.lock();
        for peer in inner.status.peers.iter_mut().filter(|peer| peer.device_id == device_id) {
            peer.device_id.clear();
        }
        if inner.program.is_some()
            && let Err(e) = inner.send(&Request { command: "forget", device_id, ..Request::default() })
        {
            log!("tailnet: forget a device: {e:#}");
        }
    }

    /// 立即查找同一账号里还没认出的电脑。
    pub fn scan(&self) {
        let mut inner = self.shared.lock();
        if inner.program.is_some()
            && let Err(e) = inner.send(&Request::plain("scan"))
        {
            log!("tailnet: scan: {e:#}");
        }
    }

    /// 停止后台程序，不再启动。
    pub fn close(&self) {
        let mut inner = self.shared.lock();
        inner.is_closed = true;
        inner.stdin = None;
        self.shared.changed.notify_all();
        let _ = self.shared.changed.wait_timeout_while(inner, EXIT_LIMIT, |inner| inner.program.is_some());
    }

    /// 常驻节点使用的凭据，后台程序没有运行时为空。
    pub fn node_ticket(&self) -> Option<Ticket> {
        self.shared.lock().node_ticket
    }

    /// 给一个会话窗口新发一份凭据。
    pub fn issue_ticket(&self) -> Result<Ticket> {
        self.shared.lock().allow(0)
    }
}

impl Shared {
    fn lock(&self) -> MutexGuard<'_, Inner> {
        self.inner.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// 需要时启动后台程序，读取它的输出，异常退出后隔一段时间再启动。
    fn supervise(&self) {
        let mut wait = RESTART_WAIT_MIN;
        loop {
            {
                let inner = self.lock();
                let inner = self
                    .changed
                    .wait_while(inner, |inner| !inner.is_wanted && !inner.is_closed)
                    .unwrap_or_else(PoisonError::into_inner);
                if inner.is_closed {
                    return;
                }
            }
            let started = Instant::now();
            if let Err(e) = self.run_once() {
                log!("tailnet: {e:#}");
            }
            self.reset();
            if started.elapsed() > STABLE_AFTER {
                wait = RESTART_WAIT_MIN;
            }
            let inner = self.lock();
            if inner.is_wanted && !inner.is_closed {
                log!("tailnet: the helper ended; starting it again in {} s", wait.as_secs());
                let _ = self.changed.wait_timeout_while(inner, wait, |inner| inner.is_wanted && !inner.is_closed);
                wait = (wait * 2).min(RESTART_WAIT_MAX);
            }
        }
    }

    /// 运行后台程序，直到它退出。
    fn run_once(&self) -> Result<()> {
        let mut child = spawn(&self.options)?;
        let stdout = child.stdout.take().context("no stdout")?;
        forward_log(child.stderr.take().context("no stderr")?)?;
        {
            let mut inner = self.lock();
            if inner.is_wanted && !inner.is_closed {
                inner.stdin = child.stdin.take();
            }
        }
        // 上面没有取走标准输入时在这里关闭它，后台程序会随即退出
        drop(child.stdin.take());
        for line in BufReader::new(stdout).lines() {
            match line.map_err(anyhow::Error::from).and_then(|line| Ok(serde_json::from_str(&line)?)) {
                Ok(event) => self.handle(event),
                Err(e) => log!("tailnet: unexpected output: {e:#}"),
            }
        }
        wait_exit(&mut child)
    }

    fn handle(&self, event: Event) {
        match event {
            Event::Ready { address } => {
                let mut inner = self.lock();
                inner.program = Some(address);
                match inner.allow(self.options.node_port) {
                    Ok(ticket) => inner.node_ticket = Some(ticket),
                    Err(e) => log!("tailnet: node ticket: {e:#}"),
                }
                inner.send_identity();
                if inner.real_interfaces != RealInterfaces::default() {
                    inner.send_real_interfaces();
                }
                log!("tailnet: ready");
            }
            Event::Status(status) => {
                let mut inner = self.lock();
                if inner.status.state != status.state {
                    log!("tailnet: {}", status.state);
                }
                if inner.status.problem != status.problem {
                    log!("tailnet: problem: [{}] {}", status.problem, status.problem_detail);
                }
                inner.status = status;
            }
            Event::Error { command, message } => {
                log!("tailnet: {command}: {message}");
                self.lock().status.problem = PROBLEM_COMMAND.to_owned();
            }
        }
        (self.notify)();
    }

    fn reset(&self) {
        {
            let mut inner = self.lock();
            inner.stdin = None;
            inner.program = None;
            inner.node_ticket = None;
            inner.status = Status::default();
        }
        self.changed.notify_all();
        (self.notify)();
    }
}

impl Inner {
    /// 允许持有新令牌的程序使用 Tailscale 端口，`port` 为 0 时自动选择端口。
    fn allow(&mut self, port: u16) -> Result<Ticket> {
        let program = self.program.context("the helper is not running")?;
        let mut ticket = Ticket { program, token: [0; 16] };
        getrandom::fill(&mut ticket.token).map_err(|e| anyhow!("random token: {e}"))?;
        self.send(&Request { command: "allow", token: ticket.token_text(), port, ..Request::default() })?;
        Ok(ticket)
    }

    /// 后台程序没有运行时不发送，等它启动后再发。
    fn send_identity(&mut self) {
        if self.program.is_none() || self.identity.device_id.is_empty() {
            return;
        }
        let identity = self.identity.clone();
        if let Err(e) = self.send(&Request::identity(&identity)) {
            log!("tailnet: identity: {e:#}");
        }
    }

    /// 后台程序没有运行时不发送，等它启动后再发。
    fn send_real_interfaces(&mut self) {
        if self.program.is_none() {
            return;
        }
        if let Err(e) = self.send(&Request::interfaces(self.real_interfaces)) {
            log!("tailnet: interfaces: {e:#}");
        }
    }

    fn send(&mut self, request: &Request) -> Result<()> {
        let stdin = self.stdin.as_mut().context("the helper is not running")?;
        let mut line = serde_json::to_vec(request)?;
        line.push(b'\n');
        stdin.write_all(&line).context("write to the helper")
    }
}

fn program_path() -> PathBuf {
    if let Some(path) = std::env::var_os("RC_TEST_TAILNET_HELPER") {
        return PathBuf::from(path);
    }
    std::env::current_exe().unwrap_or_default().with_file_name(PROGRAM)
}

fn spawn(options: &Options) -> Result<Child> {
    let path = program_path();
    let mut command = Command::new(&path);
    command
        .arg("-state-dir")
        .arg(&options.state_dir)
        .arg("-hostname")
        .arg(&options.hostname)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    if let Some(url) = std::env::var_os("RC_TEST_TAILNET_CONTROL") {
        command.arg("-control-url").arg(url);
    }
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }
    command.spawn().with_context(|| format!("start {}", path.display()))
}

/// 后台程序的日志里可能有 IP，逐行交给 `log!`，由它去掉。
fn forward_log(stderr: ChildStderr) -> Result<()> {
    let forward = move || {
        for line in BufReader::new(stderr).split(b'\n').map_while(std::io::Result::ok) {
            log!("{PROGRAM}: {}", String::from_utf8_lossy(&line).trim_end());
        }
    };
    std::thread::Builder::new().name("tailnet-log".into()).spawn(forward).context("read the helper's log")?;
    Ok(())
}

/// 输出已经关闭，等进程退出，超过时限就结束它。
fn wait_exit(child: &mut Child) -> Result<()> {
    let deadline = Instant::now() + EXIT_LIMIT;
    loop {
        if let Some(status) = child.try_wait()? {
            if !status.success() {
                bail!("the helper exited with {status}");
            }
            return Ok(());
        }
        if Instant::now() > deadline {
            child.kill()?;
            child.wait()?;
            bail!("the helper did not exit and was stopped");
        }
        std::thread::sleep(Duration::from_millis(50));
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn helper_output_is_understood() {
        let ready = r#"{"event":"ready","address":"127.0.0.1:50123"}"#;
        let Ok(Event::Ready { address }) = serde_json::from_str(ready) else { panic!("ready") };
        assert_eq!(address.port(), 50123);

        let running = r#"{"event":"status","state":"Running","address":"100.64.0.1","account":"me",
            "problem":"no-derp-home","problem_detail":"no relay",
            "peers":[{"name":"home","address":"100.64.0.2","is_online":true,"route":"relay:tok",
                      "device_id":"a1","device_name":"书房"},
                     {"name":"office","address":"100.64.0.3","is_online":false}]}"#;
        let Ok(Event::Status(status)) = serde_json::from_str(running) else { panic!("status") };
        assert_eq!((status.state.as_str(), status.login_url.as_str()), ("Running", ""));
        assert_eq!((status.problem.as_str(), status.problem_detail.as_str()), ("no-derp-home", "no relay"));
        assert_eq!(status.peers.len(), 2);
        assert_eq!((status.peers[0].route.as_str(), status.peers[1].is_online), ("relay:tok", false));
        assert_eq!((status.peers[0].device_id.as_str(), status.peers[0].device_name.as_str()), ("a1", "书房"));
        assert_eq!(status.peers[1].device_id, "");

        let error = r#"{"event":"error","command":"login","message":"no network"}"#;
        let Ok(Event::Error { command, message }) = serde_json::from_str(error) else { panic!("error") };
        assert_eq!((command.as_str(), message.as_str()), ("login", "no network"));
    }

    #[test]
    fn every_problem_has_a_description() {
        assert_eq!(describe_problem(""), "");
        for problem in ["network-status", "login-state", "no-derp-home", PROBLEM_COMMAND, "not-known-yet"] {
            assert!(!describe_problem(problem).is_empty(), "{problem}");
        }
    }

    #[test]
    fn requests_leave_out_empty_fields() {
        let login = serde_json::to_string(&Request::plain("login")).unwrap();
        assert_eq!(login, r#"{"command":"login"}"#);
        let allow = Request { command: "allow", token: "00ff".into(), port: 47820, ..Request::default() };
        assert_eq!(serde_json::to_string(&allow).unwrap(), r#"{"command":"allow","token":"00ff","port":47820}"#);
        let identity = Identity { device_id: "a1".into(), device_name: "书".repeat(70), blocked: vec!["b2".into()] };
        let line = serde_json::to_string(&Request::identity(&identity)).unwrap();
        let expected = format!(
            r#"{{"command":"identity","device_id":"a1","device_name":"{}","blocked":["b2"]}}"#,
            "书".repeat(66)
        );
        assert_eq!(line, expected);
        let restored = serde_json::to_string(&Request::interfaces(RealInterfaces { ipv4: 8, ipv6: 0 })).unwrap();
        assert_eq!(restored, r#"{"command":"interfaces","ipv4":8,"ipv6":0}"#);
    }

    #[test]
    fn nothing_runs_until_someone_signs_in() {
        let options =
            Options { state_dir: PathBuf::from("unused"), hostname: "desklink-test".into(), node_port: 47820 };
        let tailnet = Tailnet::new(options, false, || {});
        assert_eq!(tailnet.status(), Status::default());
        assert!(tailnet.node_ticket().is_none());
        assert!(tailnet.issue_ticket().is_err());
        tailnet.close();
    }
}
