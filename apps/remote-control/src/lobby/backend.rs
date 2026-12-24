//! What the lobby window works with: the node (in this process, or in the
//! service's helper over a pipe), the latest snapshot of it, and the session
//! windows this computer opened. The window only draws `Snap` and calls the
//! methods here.

use std::{
    collections::{BTreeMap, BTreeSet},
    io::{BufRead, Write},
    path::{Path, PathBuf},
    sync::{
        Arc, Mutex,
        atomic::{AtomicBool, AtomicU32, AtomicU64, Ordering},
    },
    time::{Duration, Instant},
};

use anyhow::{Context, Result, anyhow};
use iroh::{EndpointId, SecretKey};

use super::diagnostics::{self, Material};
use super::session_files::SessionFiles;
use super::visit::{self, VisitFailure, VisitRequest, VisitSlot, Visited};
use crate::{
    assist::{recent::{Recent, RecentList}, vault::Vault},
    files::api::{FileTransferHandle, FileUiEvent, TransferState},
    host::HostArgs, install, log, net::{self, PathKind}, node, unreachable::Cause,
};

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Snap {
    pub me: String,
    /// The node runs in the service's helper.
    pub service: bool,
    /// Local hardware form factor (`rc_proto::proto::FORM_*`).
    pub form: u8,
    pub name: String,
    /// The name set in the settings (empty: the computer name).
    pub set_name: String,
    pub public: bool,
    pub lan: bool,
    /// Direct connections go past a proxy program's virtual adapter.
    pub bypass_proxy: bool,
    /// The service's options.
    pub boot: bool,
    pub lock: bool,
    pub awake: bool,
    pub wake_display_on_connect: bool,
    pub privacy_screen: bool,
    pub privacy_look: crate::privacy_look::CoverLook,
    pub language: crate::i18n::LangPref,
    pub theme: crate::theme::ThemePref,
    /// 只被控: no way of controlling other devices in the window.
    pub host_only: bool,
    /// Other devices may control this computer.
    pub allow_control: bool,
    /// "My computers" may open terminals and run commands here, and as administrator.
    pub allow_commands: bool,
    pub allow_admin: bool,
    pub assist: AssistSnap,
    /// The built-in Tailscale; `None` where this build has no helper for it.
    pub tailscale: Option<TailscaleSnap>,
    /// Show fleet management & batch deployment UI (enabled via `desklink set fleet on`).
    pub fleet_mode: bool,
    pub file_save_dir: String,
    pub files_active: bool,
    pub files_supported: bool,
    /// Own relays, tried in turn.
    pub relays: Vec<Relay>,
    /// Configured preference, independent of probe/guest-list status.
    pub relay_primary: bool,
    /// The update of this app under way, or how the last one went.
    pub update: crate::update::Progress,
    pub hosting: Option<String>,
    /// The connection of `hosting` broke; its place is kept until it is back.
    pub is_hosting_lost: bool,
    pub asking: Option<String>,
    pub notice: Option<(String, String)>,
    pub suggest: Option<String>,
    pub codes: Vec<Code>,
    pub batch: Option<BatchSnap>,
    pub devs: Vec<Dev>,
    pub vdisplay_recovery: bool,
    pub vdriver: Option<VDriverSnap>,
    pub vdisplays: Vec<VDispSnap>,
}

/// Remote assistance on this computer: who has the code or the password may come in.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct AssistSnap {
    pub allowed: bool,
    /// Empty while assistance is off.
    pub code: String,
    /// The device ID; empty without the public nodes, which it is looked up through.
    pub id: String,
    pub allow_password: bool,
    pub has_password: bool,
    /// Too many wrong tries: nobody new comes in for this long.
    pub pause_secs: u64,
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct TailscaleSnap {
    pub on: bool,
    /// Tailscale's own word for it ("NeedsLogin", "Starting", "Running"); empty while it is not running.
    pub state: String,
    pub login_url: String,
    pub address: String,
    pub account: String,
    pub key_expiry: String,
    pub problem: String,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct BatchSnap {
    pub enrolled: usize,
    pub max_devices: usize,
    pub remaining_secs: u64,
    pub usable: bool,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct VDriverSnap {
    /// "not_installed", "installing", "installed", or "failed".
    pub status: String,
    pub last_width: u16,
    pub last_height: u16,
    pub last_hz: u16,
    pub error: String,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct VDispSnap {
    pub slot: u8,
    pub id: String,
    pub device_name: String,
    pub width: u16,
    pub height: u16,
    pub hz: u16,
    pub dpi_percent: u16,
    /// "persistent", "temporary", or "auto".
    pub kind: String,
    /// "local" or "remote".
    pub source_kind: String,
    pub source_name: String,
    pub expires_in_secs: Option<u64>,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Relay {
    pub url: String,
    /// "home" (the primary, answering), "pdown" (the primary, not answering),
    /// "on" / "down" (another relay answering or not), "fail" (guest list) or "wait".
    pub state: String,
    /// With "pdown": the relay carrying the data meanwhile.
    pub via: String,
    /// The round trip of the node's last probe, if it answered.
    pub rtt_ms: Option<u32>,
}

/// How a message to the user feels.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Tone {
    Ok,
    Info,
    Warn,
    Err,
}

#[derive(Clone, Debug)]
pub struct Note {
    pub tone: Tone,
    pub text: String,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Code {
    pub token: String,
    pub age_s: u64,
    pub text: String,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Status {
    Checking,
    Online { rtt_ms: f64, path: PathKind },
    Offline,
    Unreachable,
    Refused(u8),
}

#[derive(Clone, Debug, PartialEq)]
pub struct Dev {
    pub id: EndpointId,
    pub listed: bool,
    pub auto: bool,
    /// Met this run: "lan", "code" or "-".
    pub met: String,
    pub status: Status,
    pub on_lan: bool,
    pub name: String,
    pub ask: Ask,
    pub phone: bool,
    pub platform: u8,
    pub form: u8,
    /// App version reported by the peer in MeetHi/MeetWelcome (empty for older peers).
    pub version: String,
    /// Why it is `Offline` or `Unreachable`.
    pub cause: Option<Cause>,
}

impl Dev {
    // The controller's local auto-accept flag describes the opposite direction.
    pub fn can_remote_update(&self) -> bool {
        self.listed && !self.phone && self.platform == rc_proto::proto::PLATFORM_WINDOWS
    }

    /// The file transfer window opens for the user's own computers.
    pub(super) fn can_browse(&self) -> bool {
        self.listed && self.auto && !self.phone
    }

    /// Online sends now, offline queues only for My Devices. None disables submission.
    pub(super) fn send_online(&self) -> Option<bool> {
        let online = matches!(self.status, Status::Online { .. });
        (online || self.listed && self.auto).then_some(online)
    }
}

/// A request to remember each other, while it waits for an answer.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Ask {
    None,
    /// This computer asked.
    Out,
    /// The other side asked.
    In,
}

/// Built with `--features preview`: see `Cargo.toml`.
pub const PREVIEW: bool = cfg!(feature = "preview");

/// The preview's made-up devices, one of each kind the list draws.
fn preview_snap() -> String {
    let id = |n: u8| SecretKey::from_bytes(&[n; 32]).public();
    let mut t = format!("me\t{}\t0\t{}\n", id(9), crate::discovery::local_device_form());
    t.push_str("settings\t主力机\t主力机\t1\t1\t0\t0\t0\tzh\t0\tauto\n");
    t.push_str("control\t1\t0\t0\n");
    let paused = if std::env::var_os("RC_PREVIEW_STATES").is_some() { 540 } else { 0 };
    t.push_str(&format!("assist\t1\tK7MP3XQ9\t493 327 013\t0\t0\t{paused}\n"));
    t.push_str("tailscale\t0\t\t\t\t\t\t\n");
    // `RC_PREVIEW_RELAYS=0`: the usual case, no relay of one's own.
    if std::env::var("RC_PREVIEW_RELAYS").as_deref() != Ok("0") {
        t.push_str("relay\thttps://relay-a.example.com\thome\t\t23\n");
        t.push_str("relay\thttps://relay-b.example.com\ton\t\t41\n");
    }
    // (n, listed, auto, status, rtt, path, on_lan, name, ask, phone, form, platform)
    let devs = [
        (1, "1", "1", "online", "9.0", "1", "0", "笔记本", "-", "0", "2", 2),
        (2, "1", "1", "online", "12.0", "1", "0", "我的手机", "-", "1", "3", 1),
        (3, "1", "1", "online", "4.0", "1", "0", "无头服务器", "-", "0", "1", 4),
        (4, "1", "0", "online", "3.0", "1", "0", "台式机", "-", "0", "1", 3),
        (5, "1", "0", "unreachable", "0", "0", "0", "公司电脑", "-", "0", "1", 2),
        (6, "0", "0", "online", "1.0", "1", "1", "书房笔记本", "in", "0", "2", 2),
    ];
    // `RC_PREVIEW_EMPTY=1`: no devices (the empty page); `RC_PREVIEW_STATES=1`:
    // more of what a card can show (see `Backend::start`); `RC_PREVIEW_EXTRA`:
    // more snapshot lines, with `|` between fields and `;` between lines.
    if let Ok(extra) = std::env::var("RC_PREVIEW_EXTRA") {
        t.push_str(&extra.replace('|', "\t").replace(';', "\n"));
        t.push('\n');
    }
    if std::env::var_os("RC_PREVIEW_EMPTY").is_some() {
        return t;
    }
    for (n, listed, auto, st, rtt, path, lan, name, ask, phone, form, platform) in devs {
        t.push_str(&format!("dev\t{}\t{listed}\t{auto}\tlan\t{st}\t{rtt}\t{path}\t{lan}\t{name}\t{ask}\t{phone}\t{form}\t\t{platform}\tlocal-tailscale\n", id(n)));
    }
    if std::env::var_os("RC_PREVIEW_STATES").is_some() {
        t.push_str(&format!("dev\t{}\t0\t0\tlan\tonline\t2.0\t1\t1\t会议室电脑\t-\t0\t1\n", id(7)));
        t.push_str(&format!("dev\t{}\t1\t0\tlan\toffline\t0\t0\t0\t旧笔记本\t-\t0\t2\t\t0\tpeer-offline\n", id(8)));
        t.push_str("asking\t台式机\n");
        let (tok_a, txt_a) = preview_make_code([0xA1; 8]);
        let (tok_b, txt_b) = preview_make_code([0xB2; 8]);
        t.push_str(&format!("code\t{tok_a}\t40\t{txt_a}\n"));
        t.push_str(&format!("code\t{tok_b}\t900\t{txt_b}\n"));
    }
    t
}

/// The preview's stand-in for going into another computer: `WRNG2345` is a wrong code.
fn preview_visit(target: &str, typed: &str) -> Result<Visited> {
    std::thread::sleep(Duration::from_millis(1200));
    anyhow::ensure!(
        !typed.replace(' ', "").eq_ignore_ascii_case("WRNG2345"),
        "{}{}",
        crate::assist::WRONG_SECRET,
        crate::i18n::tr("验证码或密码不对，还可以试 4 次", "Wrong code or password, 4 tries left")
    );
    let device = target.trim().parse().unwrap_or_else(|_| SecretKey::from_bytes(&[42; 32]).public());
    Ok(Visited { device, name: crate::i18n::tr("客厅电脑", "Living Room PC").into(), is_password: typed.len() != 8 })
}

/// Builds a structurally valid `rc1...` connection code for preview builds.
fn preview_make_code(token: [u8; 8]) -> (String, String) {
    let device = SecretKey::from_bytes(&[9; 32]).public();
    let code = rc_ident::conn_code::ConnCode {
        device,
        token,
        find: rc_ident::conn_code::Find::Public(0),
        addrs: vec!["192.168.1.42:51420".parse().unwrap()],
    };
    let mut tok_hex = String::with_capacity(16);
    for b in token {
        use std::fmt::Write;
        let _ = write!(&mut tok_hex, "{b:02x}");
    }
    (tok_hex, code.encode())
}

fn parse_snap(text: &str) -> (Snap, bool, bool) {
    let mut s = Snap { wake_display_on_connect: true, ..Snap::default() };
    let mut has_lang = false;
    let mut has_theme = false;
    let mut relay_primary = None;
    for line in text.lines() {
        let f: Vec<&str> = line.split('\t').collect();
        let g = |i: usize| f.get(i).copied().unwrap_or("").to_string();
        match f[0] {
            "me" => {
                s.me = g(1);
                s.service = g(2) == "1";
                s.form = g(3).parse().unwrap_or(0);
            }
            "settings" => {
                s.name = g(1);
                s.set_name = g(2);
                let on = |i: usize| g(i) == "1";
                (s.public, s.lan) = (on(3), on(4));
                (s.boot, s.lock, s.awake) = (on(5), on(6), on(7));
                let lang_field = g(8);
                if !lang_field.is_empty() {
                    s.language = crate::i18n::LangPref::parse(&lang_field);
                    has_lang = true;
                }
                s.host_only = on(9);
                let theme_field = g(10);
                if !theme_field.is_empty() {
                    s.theme = crate::theme::ThemePref::parse(&theme_field);
                    has_theme = true;
                }
                s.fleet_mode = on(11);
                s.file_save_dir = g(12);
                relay_primary = f.get(13).map(|&v| v == "1");
                // Older nodes omit this field. Only an explicit 0 opts out.
                s.wake_display_on_connect = f.get(14) != Some(&"0");
                s.privacy_screen = on(15);
                s.privacy_look = crate::privacy_look::CoverLook::parse(&g(16));
                // Older nodes omit this field and never go past a proxy.
                s.bypass_proxy = on(17);
            }
            "control" => (s.allow_control, s.allow_commands, s.allow_admin) = (g(1) == "1", g(2) == "1", g(3) == "1"),
            "assist" => {
                s.assist = AssistSnap {
                    allowed: g(1) == "1",
                    code: g(2),
                    id: g(3),
                    allow_password: g(4) == "1",
                    has_password: g(5) == "1",
                    pause_secs: g(6).parse().unwrap_or(0),
                };
            }
            "tailscale" => {
                s.tailscale = Some(TailscaleSnap {
                    on: g(1) == "1",
                    state: g(2),
                    login_url: g(3),
                    address: g(4),
                    account: g(5),
                    key_expiry: g(6),
                    problem: g(7),
                });
            }
            "relay" => s.relays.push(Relay { url: g(1), state: g(2), via: g(3), rtt_ms: g(4).parse().ok() }),
            "files-active" => s.files_active = true,
            "files-supported" => s.files_supported = true,
            "update" => s.update = crate::update::Progress::parse(&f[1..]),
            "hosting" => {
                s.hosting = Some(g(2));
                s.is_hosting_lost = g(3) == "lost";
            }
            "asking" => s.asking = Some(g(1)),
            "notice" => s.notice = Some((g(1), g(2))),
            "suggest" => s.suggest = Some(g(1)),
            "code" => s.codes.push(Code { token: g(1), age_s: g(2).parse().unwrap_or(0), text: g(3) }),
            "batch" => {
                s.batch = Some(BatchSnap {
                    enrolled: g(1).parse().unwrap_or(0),
                    max_devices: g(2).parse().unwrap_or(0),
                    remaining_secs: g(3).parse().unwrap_or(0),
                    usable: g(4) == "1",
                });
            }
            "dev" => {
                let Ok(id) = g(1).parse() else { continue };
                let st = g(5);
                let status = match st.as_str() {
                    "online" => Status::Online {
                        rtt_ms: g(6).parse().unwrap_or(0.0),
                        path: PathKind::from_code(g(7).parse().unwrap_or(0)),
                    },
                    "offline" => Status::Offline,
                    "unreachable" => Status::Unreachable,
                    s if s.starts_with("refused:") => Status::Refused(s[8..].parse().unwrap_or(1)),
                    _ => Status::Checking,
                };
                s.devs.push(Dev {
                    id,
                    listed: g(2) == "1",
                    auto: g(3) == "1",
                    met: g(4),
                    status,
                    on_lan: g(8) == "1",
                    name: g(9),
                    ask: match g(10).as_str() {
                        "out" => Ask::Out,
                        "in" => Ask::In,
                        _ => Ask::None,
                    },
                    phone: g(11) == "1",
                    form: g(12).parse().unwrap_or(0),
                    version: g(13),
                    platform: g(14).parse().unwrap_or(rc_proto::proto::PLATFORM_PC),
                    cause: Cause::parse(&g(15)),
                });
            }
            "vdisplay-recovery" => s.vdisplay_recovery = true,
            "vdriver" => {
                s.vdriver = Some(VDriverSnap {
                    status: g(1),
                    last_width: g(2).parse().unwrap_or(crate::vdisplay::DEFAULT_WIDTH),
                    last_height: g(3).parse().unwrap_or(crate::vdisplay::DEFAULT_HEIGHT),
                    last_hz: g(4).parse().unwrap_or(crate::vdisplay::DEFAULT_HZ),
                    error: g(5),
                });
            }
            "vdisp" => {
                let Ok(slot) = g(1).parse::<u8>() else { continue };
                s.vdisplays.push(VDispSnap {
                    slot,
                    id: g(2),
                    device_name: g(3),
                    width: g(4).parse().unwrap_or(0),
                    height: g(5).parse().unwrap_or(0),
                    hz: g(6).parse().unwrap_or(60),
                    dpi_percent: g(7).parse().unwrap_or(100),
                    kind: g(8),
                    source_kind: g(9),
                    source_name: g(10),
                    expires_in_secs: f.get(11).and_then(|v| v.parse::<u64>().ok()),
                });
            }
            _ => {}
        }
    }
    s.relay_primary = relay_primary.unwrap_or_else(|| {
        s.relays.first().is_some_and(|r| matches!(r.state.as_str(), "home" | "pdown"))
    });
    (s, has_lang, has_theme)
}

#[allow(dead_code)]
fn parse(text: &str) -> Snap {
    parse_snap(text).0
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SessionState {
    Connecting,
    /// The other side's user is asked.
    Waiting,
    Connected,
    /// Only a public relay left: the picture is paused.
    Paused,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct SessionRoute {
    pub path: PathKind,
    /// Measured RTT in tenths of a millisecond (None when unmeasured/pending).
    pub rtt_tenths_ms: Option<u32>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct SessionInfo {
    pub state: SessionState,
    pub since: Instant,
    pub route: Option<SessionRoute>,
}

struct SessionEntry {
    name: String,
    state: SessionState,
    since: Instant,
    route: Option<SessionRoute>,
    child_pid: Option<u32>,
    cancelled: bool,
    files: Option<SessionFiles>,
}

/// A deletion that waits for its toast to go (or for the window/app to close).
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Undoable {
    Relay(String),
}

enum Mode {
    Local(node::Node, FileTransferHandle),
    /// The service's helper runs the node.
    Remote(FileTransferHandle),
    /// Neither (between the two, or the local node failed to start).
    Off,
}

fn queue_file_event(events: &mut Vec<FileUiEvent>, mut event: FileUiEvent) {
    if let FileUiEvent::Jobs { peer, jobs } = &mut event
        && let Some(index) = events.iter().position(|e| matches!(e, FileUiEvent::Jobs { peer: p, .. } if p == peer))
        && let FileUiEvent::Jobs { jobs: older, .. } = events.remove(index)
    {
        // A completed job disappears from the next snapshot; keep it until the UI reads it.
        for complete in older.into_iter().filter(|job| matches!(job.state, TransferState::Complete)) {
            if let Some(next) = jobs.iter_mut().find(|job| job.id == complete.id) {
                *next = complete;
            } else {
                jobs.push(complete);
            }
        }
    }
    events.push(event);
}

struct Sh {
    key: PathBuf,
    lan: bool,
    /// The node always runs here, never the service's (tests).
    own_node: bool,
    view_args: Vec<String>,
    #[cfg(windows)]
    hevc_caps: Arc<std::sync::OnceLock<u8>>,
    rt: tokio::runtime::Runtime,
    mode: Mutex<Mode>,
    file_events: Mutex<Vec<FileUiEvent>>,
    file_task_peers: Mutex<BTreeSet<EndpointId>>,
    snap: Mutex<Snap>,
    /// Bumped before mutations and explicit refreshes so older in-flight polls
    /// never overwrite fresher snapshots.
    snap_gen: AtomicU64,
    /// Why there is no snapshot now.
    trouble: Mutex<Option<String>>,
    repaint: Mutex<Option<Box<dyn Fn() + Send + Sync>>>,
    sessions: Mutex<BTreeMap<EndpointId, SessionEntry>>,
    /// Installing or removing the service.
    busy: Mutex<Option<String>>,
    /// Creating, closing or installing virtual display / driver.
    vdisplay_busy: AtomicBool,
    /// Writing the diagnostics file.
    exporting: AtomicBool,
    vdisplay_recover_failed: AtomicBool,
    /// The lobby's own messages (sessions, install), not yet shown.
    notes: Mutex<Vec<Note>>,
    job: Mutex<Option<Job>>,
    visit: Mutex<VisitSlot>,
    recents: Mutex<RecentList>,
    /// The passwords the user chose to remember.
    vault: Vault,
    undoables: Mutex<Vec<(u64, Undoable)>>,
    transfers: super::transfer::TransferWindows,
    /// Cached SCM status so UI frames never block on SCM RPCs.
    service_installed: AtomicBool,
    service_other: AtomicBool,
    service_missing: AtomicBool,
    retired: AtomicBool,
    /// Start at login is on here but turned off in System Settings.
    #[cfg(target_os = "macos")]
    boot_blocked: AtomicBool,
    /// Whether the window shows (not only the tray icon).
    visible: AtomicBool,
    /// Counts the window's showings: the node takes a window shown again as
    /// a lobby opened again (`window_id`).
    shown: AtomicU32,
}

/// A request that waits for the network (the own relay), run on a thread.
#[derive(Clone, Debug)]
pub struct Job {
    /// The request's first field.
    pub what: String,
    /// `None` while it runs.
    pub answer: Option<Result<String, String>>,
}

#[derive(Clone)]
pub struct Backend {
    sh: Arc<Sh>,
}

pub(super) fn parse_node_reply(answer: &str) -> Result<String> {
    // Admin replies use a newline before the payload, which can contain tabs.
    if let Some(payload) = answer.strip_prefix("ok\n") {
        return Ok(payload.to_string());
    }
    match answer.split_once('\t') {
        Some(("ok", rest)) => Ok(rest.to_string()),
        Some(("err", e)) => Err(anyhow!("{e}")),
        _ if answer == "ok" => Ok(String::new()),
        _ => Err(anyhow!("bad answer: {answer}")),
    }
}

#[cfg(test)]
mod admin_reply_tests {
    use super::*;

    #[test]
    fn remote_update_service_reply_preserves_tabbed_and_multiline_payload() {
        for (wire, expected) in [
            ("ok\nupdating\t1.2.9", "updating\t1.2.9"),
            ("ok\nup_to_date\t1.2.9", "up_to_date\t1.2.9"),
            ("ok\nunknown\tstream closed", "unknown\tstream closed"),
            ("ok\nversion=1.2.9\nservice=1\n", "version=1.2.9\nservice=1\n"),
            ("ok\tlegacy", "legacy"),
            ("ok", ""),
        ] {
            assert_eq!(parse_node_reply(wire).unwrap(), expected);
        }
        assert_eq!(parse_node_reply("err\tdenied\n").unwrap_err().to_string(), "denied\n");
        assert!(parse_node_reply("bad\nupdating\t1.2.9").is_err());
    }
}

impl Sh {
    fn changed(&self) {
        if let Some(f) = self.repaint.lock().unwrap().as_ref() {
            f();
        }
    }

    fn note(&self, tone: Tone, text: impl Into<String>) {
        let text = text.into();
        log!("lobby: {text}");
        self.notes.lock().unwrap().push(Note { tone, text });
        self.changed();
    }

    /// One request to the node; the answer's text, or the node's error.
    fn request(&self, line: &str) -> Result<String> {
        // The node may wait for the network (the own relay): not under the lock.
        let local = match &*self.mode.lock().unwrap() {
            Mode::Local(n, _) => Some(n.clone()),
            Mode::Remote(_) => None,
            Mode::Off => return Err(anyhow!("{}", crate::i18n::tr("正在启动", "Starting up"))),
        };
        let answer = match local {
            Some(n) => n.request(line),
            None => {
                let seconds = if line == "vdisplay-recover" || line.starts_with("vdisplay-recover\t") || line.starts_with("vdisplay-close\t") { 30 } else { 1 };
                crate::pipe::call(node::PIPE, line, Duration::from_secs(seconds))?
            }
        };
        parse_node_reply(&answer)
    }

    fn file_transfer(&self) -> Option<FileTransferHandle> {
        let snap = self.snap.lock().unwrap();
        if snap.host_only { return None; }
        let supported = snap.files_supported;
        drop(snap);
        match &*self.mode.lock().unwrap() {
            Mode::Local(_, handle) => Some(handle.clone()),
            Mode::Remote(handle) if supported => Some(handle.clone()),
            _ => None,
        }
    }

    fn start_local(self: &Arc<Self>) {
        let host = HostArgs::defaults();
        let mut opts = host.node_options(false);
        opts.key = self.key.clone();
        opts.lan = self.lan;
        match self.rt.block_on(node::Node::start(opts)) {
            Ok(n) => {
                log!("lobby: node running here");
                let lobby = Arc::downgrade(self);
                let files = n.file_worker(move |event| {
                    if let Some(sh) = lobby.upgrade() { sh.file_event(event); }
                });
                *self.mode.lock().unwrap() = Mode::Local(n, files);
                *self.trouble.lock().unwrap() = None;
            }
            Err(e) => {
                log!("lobby: node: {e:#}");
                *self.trouble.lock().unwrap() = Some(format!("{e:#}"));
            }
        }
    }

    /// Opens the file transfer window with `peer`, or brings the open one to the front.
    fn open_transfer(self: &Arc<Self>, peer: EndpointId, name: &str) {
        let sh = self.clone();
        let on_crash = move |log_path: &Path| {
            let why = crate::i18n::tr("文件传输窗口异常退出，详情见", "The file transfer window exited unexpectedly; see");
            sh.note(Tone::Err, format!("{why} {}", log_path.display()));
        };
        if let Err(e) = self.transfers.open(peer, name, &self.key, on_crash) {
            let why = crate::i18n::tr("无法打开文件传输窗口", "Could not open the file transfer window");
            self.note(Tone::Err, format!("{why}: {e:#}"));
        }
    }

    /// The session window with `peer` asks for files to be sent (`list`: a JSON array of paths).
    fn send_from_session(&self, peer: EndpointId, list: &str) {
        let sources = serde_json::from_str(list).context("bad file list");
        self.tell_session(peer, SessionFiles::begin);
        let sent = sources.and_then(|sources| {
            let handle = self.file_transfer().ok_or_else(|| {
                anyhow!("{}", crate::i18n::tr("文件传输不可用", "File transfer unavailable"))
            })?;
            handle.request(crate::files::api::FileCommand::Send { peer, sources })
        });
        if let Err(e) = sent {
            log!("lobby: files from the session with {}: {e:#}", peer.fmt_short());
            self.tell_session(peer, |files| files.report_problem(&format!("{e:#}")));
        }
    }

    fn tell_session(&self, peer: EndpointId, tell: impl FnOnce(&mut SessionFiles)) {
        if let Some(files) = self.sessions.lock().unwrap().get_mut(&peer).and_then(|e| e.files.as_mut()) {
            tell(files);
        }
    }

    fn file_event(&self, event: FileUiEvent) {
        match &event {
            FileUiEvent::Jobs { peer, jobs } => self.tell_session(*peer, |files| files.follow(jobs)),
            FileUiEvent::Error { peer, message } => self.tell_session(*peer, |files| files.report_problem(message)),
            FileUiEvent::Text { .. } => {}
        }
        let mut events = self.file_events.lock().unwrap();
        if let FileUiEvent::Jobs { peer, jobs } = &event {
            let mut peers = self.file_task_peers.lock().unwrap();
            if jobs.iter().any(|job| matches!(job.state, TransferState::Queued | TransferState::Running | TransferState::Interrupted)) {
                peers.insert(*peer);
            } else {
                peers.remove(peer);
            }
        }
        let notify = matches!(event, FileUiEvent::Text { .. });
        queue_file_event(&mut events, event);
        drop(events);
        if notify { super::tray::notify_text(); }
        self.changed();
    }

    fn start_remote(self: &Arc<Self>) {
        let (handle, rx) = FileTransferHandle::channel();
        let events = Arc::downgrade(self);
        let dial = events.clone();
        self.rt.spawn(crate::files::client::run(
            rx,
            move |event| {
                if let Some(sh) = events.upgrade() { sh.file_event(event); }
            },
            move |peer| {
                let dial = dial.clone();
                async move {
                    let sh = dial.upgrade().context("lobby closed")?;
                    sh.dial_service_files(peer).await
                }
            },
            crate::files::client::service_policy,
        ));
        *self.mode.lock().unwrap() = Mode::Remote(handle);
    }

    async fn dial_service_files(self: Arc<Self>, peer: EndpointId) -> Result<crate::files::client::FileLink> {
        anyhow::ensure!(
            self.file_transfer().is_some() && matches!(*self.mode.lock().unwrap(), Mode::Remote(_)),
            "file transfer is not available in this lobby"
        );
        // Reuse the same signed identity as a lobby-launched viewer without giving the
        // service any local pathname or reading its long-lived device key.
        super::transfer::dial(peer, move |line| self.request(line)).await
    }

    fn stop_local(&self) {
        let old = std::mem::replace(&mut *self.mode.lock().unwrap(), Mode::Off);
        if let Mode::Local(n, _) = old {
            self.rt.block_on(n.stop());
        }
    }

    fn stop_local_handoff(&self) {
        let old = std::mem::replace(&mut *self.mode.lock().unwrap(), Mode::Off);
        if let Mode::Local(n, _) = old {
            self.rt.block_on(n.stop_for_handoff());
        }
    }

    /// What the node knows this window by (`snapshot`, `lobby-closed`): the
    /// process and the showing.
    fn window_id(&self) -> String {
        format!("{}-{}", std::process::id(), self.shown.load(Ordering::SeqCst))
    }

    fn snapshot_query(&self) -> String {
        let verb = if self.visible.load(Ordering::SeqCst) { "snapshot" } else { "peek" };
        format!("{verb}\t{}\tfile-text", self.window_id())
    }

    fn refresh_service_cache(&self) -> bool {
        let state = install::service_running();
        let installed = state.is_some();
        let running = state == Some(true);
        let svc_exe = installed.then(install::service_exe).flatten();
        let me = install::live_exe().ok();
        let other = match (&me, &svc_exe) {
            (Some(me), Some(theirs)) => !install::same_file(me, theirs),
            _ => false,
        };
        let missing = svc_exe.as_ref().is_some_and(|p| !p.exists());
        #[cfg(windows)]
        let retired = me.as_deref().is_some_and(install::retired_image);
        #[cfg(not(windows))]
        let retired = false;
        let prev_retired = self.retired.swap(retired, Ordering::SeqCst);
        let prev_installed = self.service_installed.swap(installed, Ordering::SeqCst);
        let prev_other = self.service_other.swap(other, Ordering::SeqCst);
        let prev_missing = self.service_missing.swap(missing, Ordering::SeqCst);
        if prev_installed != installed || prev_other != other || prev_missing != missing || prev_retired != retired {
            self.changed();
        }
        running
    }

    /// While the service runs this exe, the lobby starts hidden at logon if
    /// the service starts with Windows (开机自动在线); otherwise not. On the
    /// Mac the lobby is the host: it starts at login as the setting says
    /// (once the node's settings are known), from where it is now.
    fn sync_autostart(&self, last: &mut Option<(bool, PathBuf)>) {
        let Ok(me) = install::live_exe() else { return };
        #[cfg(target_os = "macos")]
        let want = {
            let s = self.snap.lock().unwrap();
            if s.me.is_empty() || PREVIEW {
                return;
            }
            s.boot
        };
        // What removes the app's traces once the app itself is deleted.
        #[cfg(target_os = "macos")]
        if last.is_none()
            && let Err(e) = crate::cleaner::register()
        {
            log!("lobby: register the cleanup: {e:#}");
        }
        #[cfg(not(target_os = "macos"))]
        let want = match install::service_exe() {
            Some(exe) if install::same_file(&me, &exe) => self.snap.lock().unwrap().boot,
            Some(_) => return,
            None => false,
        };
        if last.as_ref().is_none_or(|(w, p)| *w != want || p != &me) {
            match install::set_autostart(&me, want) {
                Ok(()) => *last = Some((want, me)),
                Err(e) => log!("lobby: start at logon: {e:#}"),
            }
        }
        #[cfg(target_os = "macos")]
        self.boot_blocked.store(want && install::autostart_blocked(), Ordering::Relaxed);
    }

    /// Keeps the mode in line with the service (also when it is installed or
    /// removed from the command line) and the snapshot fresh.
    fn poll(self: &Arc<Self>) {
        let mut next_files = Instant::now();
        let mut files_shown = self.shown.load(Ordering::SeqCst);
        let mut last_mode_check = Instant::now() - Duration::from_secs(10);
        let mut remote_failing: Option<Instant> = None;
        let (mut last_autostart_check, mut autostart) = (Instant::now() - Duration::from_secs(60), None);
        loop {
            if last_autostart_check.elapsed() >= Duration::from_secs(5) && self.busy.lock().unwrap().is_none() {
                last_autostart_check = Instant::now();
                self.sync_autostart(&mut autostart);
            }
            if last_mode_check.elapsed() >= Duration::from_secs(1) {
                last_mode_check = Instant::now();
                let running = self.refresh_service_cache() && !self.own_node;
                // A renamed lobby must not start a second node while the service restarts.
                let busy = self.busy.lock().unwrap().is_some() || self.retired.load(Ordering::SeqCst);
                let mode = match &*self.mode.lock().unwrap() {
                    Mode::Local(..) => 0,
                    Mode::Remote(_) => 1,
                    Mode::Off => 2,
                };
                match (running, mode) {
                    (true, 0) => {
                        log!("lobby: the service runs now: it takes over");
                        self.stop_local_handoff();
                        self.start_remote();
                    }
                    (true, 2) => self.start_remote(),
                    (false, 1) if !busy => {
                        // Give a restarting service a moment.
                        if remote_failing.is_some_and(|t| t.elapsed() > Duration::from_secs(3)) {
                            log!("lobby: the service is gone: going online here");
                            *self.mode.lock().unwrap() = Mode::Off;
                            self.start_local();
                        }
                    }
                    (false, 2) if !busy => self.start_local(),
                    _ => {}
                }
            }
            // Hidden in the tray, the window does not count as open (`node::lobby_open`).
            let ask = self.snapshot_query();
            let seq = self.snap_gen.load(Ordering::SeqCst);
            match self.request(&ask) {
                Ok(text) => {
                    remote_failing = None;
                    *self.trouble.lock().unwrap() = None;
                    if text.lines().any(|line| line == "file-text")
                        && !self.file_events.lock().unwrap().iter().any(|e| matches!(e, FileUiEvent::Text { .. }))
                    {
                        match self.request("file-text").and_then(|s| Ok(serde_json::from_str::<Option<(String, String)>>(&s)?)) {
                            Ok(Some((from, text))) => self.file_event(FileUiEvent::Text { from, text }),
                            Ok(None) => {}
                            Err(e) => log!("lobby: receive text: {e}"),
                        }
                    }
                    let (s, has_lang, has_theme) = parse_snap(&text);
                    let shown = self.shown.load(Ordering::SeqCst);
                    if self.visible.load(Ordering::SeqCst)
                        && (shown != files_shown || Instant::now() >= next_files)
                        && !s.host_only
                        && let Some(files) = self.file_transfer()
                    {
                        files_shown = shown;
                        next_files = Instant::now() + Duration::from_secs(5);
                        let task_peers = self.file_task_peers.lock().unwrap();
                        for d in s.devs.iter().filter(|d| {
                            matches!(d.status, Status::Online { .. }) || d.listed && d.auto || task_peers.contains(&d.id)
                        }) {
                            if let Err(e) = files.request(crate::files::api::FileCommand::Refresh { peer: d.id }) {
                                log!("lobby: refresh file transfers: {e}");
                                break;
                            }
                        }
                    }
                    let mut cur = self.snap.lock().unwrap();
                    if self.snap_gen.load(Ordering::SeqCst) == seq {
                        if has_lang {
                            crate::i18n::set_pref(s.language);
                        }
                        if has_theme && crate::theme::set_pref(s.theme) {
                            super::host::refresh_frame();
                        }
                        if *cur != s {
                            // This edge is a transfer session, not proof that a file was saved.
                            #[cfg(target_os = "macos")]
                            let transfer_started = !cur.files_active && s.files_active
                                && !text.lines().any(|line| line == "file-text");
                            *cur = s;
                            drop(cur);
                            #[cfg(target_os = "macos")]
                            if transfer_started { super::tray::notify_transfer(); }
                            self.changed();
                        }
                    }
                }
                Err(e) => {
                    let first = remote_failing.is_none();
                    remote_failing.get_or_insert_with(Instant::now);
                    if first {
                        log!("lobby: snapshot: {e:#}");
                    }
                    let is_remote = matches!(*self.mode.lock().unwrap(), Mode::Remote(_));
                    if is_remote {
                        *self.trouble.lock().unwrap() = Some(
                            crate::i18n::tr("正在连接后台服务…", "Connecting to background service…").into(),
                        );
                        self.changed();
                    }
                }
            }
            // Hidden in the tray, nothing shows the snapshot (`set_visible`
            // refreshes it when the window shows): look once a second.
            let visible = self.visible.load(Ordering::SeqCst);
            std::thread::sleep(Duration::from_millis(if visible { 250 } else { 1000 }));
        }
    }
}

impl Backend {
    pub fn start(key: PathBuf, view_args: Vec<String>, lan: bool, visible: bool, own_node: bool) -> Result<Backend> {
        let rt = tokio::runtime::Builder::new_multi_thread().enable_all().build()?;
        let (recents, vault) = (RecentList::beside(&key), Vault::beside(&key));
        let sh = Arc::new(Sh {
            key,
            lan,
            own_node,
            view_args,
            #[cfg(windows)]
            hevc_caps: Arc::default(),
            rt,
            mode: Mutex::new(Mode::Off),
            file_events: Mutex::default(),
            file_task_peers: Mutex::default(),
            snap: Mutex::default(),
            snap_gen: AtomicU64::new(0),
            trouble: Mutex::new(Some(crate::i18n::tr("正在启动…", "Starting up…").into())),
            repaint: Mutex::default(),
            sessions: Mutex::default(),
            busy: Mutex::default(),
            vdisplay_busy: AtomicBool::new(false),
            exporting: AtomicBool::new(false),
            vdisplay_recover_failed: AtomicBool::new(false),
            notes: Mutex::default(),
            job: Mutex::default(),
            visit: Mutex::default(),
            recents: Mutex::new(recents),
            vault,
            undoables: Mutex::default(),
            transfers: Default::default(),
            service_installed: AtomicBool::new(false),
            service_other: AtomicBool::new(false),
            service_missing: AtomicBool::new(false),
            retired: AtomicBool::new(false),
            #[cfg(target_os = "macos")]
            boot_blocked: AtomicBool::new(false),
            visible: visible.into(),
            shown: Default::default(),
        });
        if PREVIEW {
            *sh.trouble.lock().unwrap() = None;
            let mut snap = parse_snap(&preview_snap()).0;
            snap.theme = crate::theme::pref();
            *sh.snap.lock().unwrap() = snap;
            if std::env::var_os("RC_PREVIEW_STATES").is_some() {
                // 笔记本 controlled, 台式机 waiting for its user; 无头服务器
                // controlled, dropping into a reconnect after 3 s.
                let id = |n: u8| SecretKey::from_bytes(&[n; 32]).public();
                let entry = |name: &str, state| SessionEntry { name: name.into(), state, since: Instant::now(), route: None, child_pid: None, cancelled: false, files: None };
                let mut s = sh.sessions.lock().unwrap();
                s.insert(id(1), entry("笔记本", SessionState::Connected));
                s.insert(id(3), entry("无头服务器", SessionState::Connected));
                s.insert(id(4), entry("台式机", SessionState::Waiting));
                drop(s);
                let s2 = sh.clone();
                std::thread::spawn(move || {
                    std::thread::sleep(Duration::from_secs(3));
                    if let Some(e) = s2.sessions.lock().unwrap().get_mut(&id(3)) {
                        e.state = SessionState::Connecting;
                    }
                    s2.changed();
                });
            }
            log!("lobby: preview: made-up devices, no node, no service");
            return Ok(Backend { sh });
        }
        #[cfg(windows)]
        start_hevc_probe(sh.hevc_caps.clone());
        if !own_node && service_up() {
            log!("lobby: the service runs: talking to it");
            sh.start_remote();
        } else {
            sh.start_local();
        }
        sh.refresh_service_cache();
        let s2 = sh.clone();
        std::thread::Builder::new().name("lobby-poll".into()).spawn(move || s2.poll())?;
        // `desklink ctl` reaches the node in this process here.
        if own_node {
            return Ok(Backend { sh });
        }
        let s3 = sh.clone();
        let pipe = format!(r"\\.\pipe\desklink-node-s{}", my_session());
        std::thread::Builder::new().name("lobby-pipe".into()).spawn(move || {
            let b = Backend { sh: s3 };
            let r = crate::pipe::serve(&pipe, crate::pipe::Access::Owner, move |req| {
                // `control <id>`: what the row's button does (for tests).
                if let Some(id) = req.strip_prefix("control\t").and_then(|i| i.trim().parse::<EndpointId>().ok()) {
                    let name = b.snap().devs.iter().find(|d| d.id == id).map_or(String::new(), |d| d.name.clone());
                    b.control(id, &name);
                    return "ok\t".into();
                }
                match b.sh.request(req) {
                    Ok(t) => format!("ok\t{t}"),
                    Err(e) => format!("err\t{e:#}"),
                }
            });
            log!("lobby pipe: {r:?}");
        })?;
        Ok(Backend { sh })
    }

    pub fn on_change(&self, f: impl Fn() + Send + Sync + 'static) {
        *self.sh.repaint.lock().unwrap() = Some(Box::new(f));
    }

    /// The preview's answer to anything that would act on the computer.
    pub fn open_transfer(&self, peer: EndpointId, name: &str) {
        if PREVIEW {
            return self.preview_only();
        }
        self.sh.open_transfer(peer, name);
    }

    pub fn preview_only(&self) {
        self.sh.note(Tone::Info, crate::i18n::tr("预览版不执行这个操作", "The preview does not do this"));
    }

    /// The preview's stand-in for a device asking to control this computer:
    /// the lobby's banner and the real confirmation popup, its answer only
    /// shown as a note. Again while it is open: the popup pulses.
    #[cfg(feature = "preview")]
    pub fn preview_incoming(&self, name: &str) {
        if self.sh.snap.lock().unwrap().asking.is_some() {
            crate::consent::peek();
            return;
        }
        self.sh.snap.lock().unwrap().asking = Some(name.to_string());
        self.sh.changed();
        let asking = crate::consent::ask(name, crate::consent::Kind::Remember, Duration::from_secs(30));
        let sh = self.sh.clone();
        let _ = std::thread::Builder::new().name("preview-ask".into()).spawn(move || {
            let answer = asking.rx.blocking_recv().unwrap_or(crate::consent::Answer::Cancelled);
            sh.snap.lock().unwrap().asking = None;
            sh.note(Tone::Info, format!("{}: {answer:?}", crate::i18n::tr("预览：弹窗的回答", "Preview: the popup said")));
        });
    }

    /// Toggles the real host "being controlled" floating dark-glass capsule in preview builds.
    #[cfg(feature = "preview")]
    pub fn preview_ctlbar(&self, name: &str) {
        static BAR: Mutex<Option<crate::ctlbar::Bar>> = Mutex::new(None);
        let mut slot = BAR.lock().unwrap();
        if slot.take().is_some() {
            self.sh.snap.lock().unwrap().hosting = None;
            self.sh.changed();
            return;
        }
        self.sh.snap.lock().unwrap().hosting = Some(name.to_string());
        self.sh.changed();
        let sh = self.sh.clone();
        *slot = Some(crate::ctlbar::show(name, move || {
            if let Ok(mut g) = BAR.lock() {
                g.take();
            }
            sh.snap.lock().unwrap().hosting = None;
            sh.note(Tone::Info, crate::i18n::tr("预览：已断开被控", "Preview: host session ended"));
        }));
    }

    pub fn snap(&self) -> Snap {
        self.sh.snap.lock().unwrap().clone()
    }

    pub(super) fn text_target_online(&self, id: EndpointId) -> Option<bool> {
        let snap = self.sh.snap.lock().unwrap();
        if snap.host_only || !snap.files_supported { return None; }
        snap.devs.iter().find(|d| d.id == id)?.send_online()
    }

    pub fn trouble(&self) -> Option<String> {
        self.sh.trouble.lock().unwrap().clone()
    }

    pub fn busy(&self) -> Option<String> {
        self.sh.busy.lock().unwrap().clone()
    }

    /// Messages for the user since the last call.
    pub fn take_notices(&self) -> Vec<Note> {
        std::mem::take(&mut *self.sh.notes.lock().unwrap())
    }

    pub fn file_transfer(&self) -> Option<FileTransferHandle> {
        self.sh.file_transfer()
    }

    pub fn take_file_events(&self, has_card: bool) -> Vec<FileUiEvent> {
        let mut events = self.sh.file_events.lock().unwrap();
        if has_card {
            return events.extract_if(.., |e| !matches!(e, FileUiEvent::Text { .. })).collect();
        }
        std::mem::take(&mut *events)
    }

    pub fn sessions(&self) -> BTreeMap<EndpointId, (String, SessionInfo)> {
        self.sh
            .sessions
            .lock()
            .unwrap()
            .iter()
            .map(|(id, e)| (*id, (e.name.clone(), SessionInfo { state: e.state, since: e.since, route: e.route })))
            .collect()
    }

    /// A request whose answer only matters if it failed (shown as a notice).
    #[cfg(target_os = "macos")]
    pub fn is_boot_blocked(&self) -> bool {
        self.sh.boot_blocked.load(Ordering::Relaxed)
    }

    pub fn act(&self, line: &str) {
        if PREVIEW {
            if self.preview_request(line).is_none() {
                self.preview_only();
            }
            return;
        }
        self.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
        if let Err(e) = self.sh.request(line) {
            self.sh.note(Tone::Err, format!("{e:#}"));
        }
        self.refresh();
    }

    pub(super) fn hotkeys(&self) -> Result<crate::hotkeys::Hotkeys> {
        let fields = self.sh.request("hotkeys")?;
        crate::hotkeys::Hotkeys::parse_fields(&fields.split('\t').collect::<Vec<_>>())
            .map_err(|e| anyhow!(e))
    }

    pub(super) fn set_hotkeys(&self, old: crate::hotkeys::Hotkeys, next: crate::hotkeys::Hotkeys) -> Result<()> {
        use crate::hotkeys::Action;
        if let Err(e) = super::tray::set_boss_key(next.get(Action::Boss)) {
            // A startup registration conflict must not block unrelated session settings.
            if cfg!(windows) || old.get(Action::Boss) != next.get(Action::Boss) {
                return Err(e);
            }
            log!("lobby: global shortcut still unavailable: {e:#}");
        }
        if let Err(e) = self.sh.request(&format!("set-hotkeys\t{}", next.ipc_fields())) {
            if let Err(rollback) = super::tray::set_boss_key(old.get(Action::Boss)) {
                return Err(e.context(format!("could not restore previous global shortcut: {rollback}")));
            }
            return Err(e);
        }
        #[cfg(target_os = "macos")]
        super::tray::reload_hotkeys();
        #[cfg(windows)]
        {
            use crate::hotkeys::win;
            use windows::Win32::{Foundation::{LPARAM, WPARAM}, UI::WindowsAndMessaging::PostMessageW};
            let hash = win::profile_hash(&self.sh.key);
            let msg = win::wm_reload_hotkeys();
            if msg != 0 {
                for hwnd in win::enum_session_windows(hash) {
                    if let Err(e) = unsafe { PostMessageW(Some(hwnd), msg, WPARAM(0), LPARAM(hash as isize)) } {
                        log!("lobby: shortcut reload notification failed: {e}");
                    }
                }
            }
        }
        Ok(())
    }

    pub fn ensure_controller_current(&self) -> Result<()> {
        self.sh.rt.block_on(crate::update::ensure_controller_current())
    }

    pub fn request(&self, line: &str) -> Result<String> {
        if PREVIEW && let Some(answer) = self.preview_request(line) {
            return Ok(answer);
        }
        self.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
        let r = self.sh.request(line);
        self.refresh();
        r
    }

    /// The preview's answer to a request that only changes what the window shows.
    fn preview_request(&self, line: &str) -> Option<String> {
        let fields: Vec<&str> = line.split('\t').collect();
        let mut snap = self.sh.snap.lock().unwrap();
        let mut answer = String::new();
        match fields[..] {
            ["revoke", token] => snap.codes.retain(|c| c.token != token),
            ["code"] => {
                let mut token = [0u8; 8];
                let _ = getrandom::fill(&mut token);
                let (token, text) = preview_make_code(token);
                snap.codes.push(Code { token, age_s: 0, text: text.clone() });
                answer = text;
            }
            ["renew-code"] => {
                answer = crate::assist::secret::create_code().unwrap_or_default();
                snap.assist.code = answer.clone();
            }
            ["share-address"] => answer = preview_make_code([0xA5; 8]).1,
            ["remember", _] | ["tailscale-scan"] => {}
            ["save-password", _] => (snap.assist.has_password, snap.assist.allow_password) = (true, true),
            ["tailscale-login"] => {
                snap.tailscale = Some(TailscaleSnap {
                    on: true,
                    state: "NeedsLogin".into(),
                    login_url: "https://login.tailscale.com/".into(),
                    ..TailscaleSnap::default()
                });
            }
            ["tailscale-logout"] => snap.tailscale = Some(TailscaleSnap::default()),
            ["set", key, value] => {
                let on = value == "1";
                match key {
                    "allow-control" => snap.allow_control = on,
                    "allow-commands" => snap.allow_commands = on,
                    "allow-assist" => {
                        snap.assist.allowed = on;
                        snap.assist.code =
                            if on { crate::assist::secret::create_code().unwrap_or_default() } else { String::new() };
                    }
                    "allow-password" => snap.assist.allow_password = on,
                    "public" => snap.public = on,
                    "lan" => snap.lan = on,
                    "bypass-proxy" => snap.bypass_proxy = on,
                    "boot" => snap.boot = on,
                    "lock" => snap.lock = on,
                    "awake" => snap.awake = on,
                    "privacy-screen" => snap.privacy_screen = on,
                    "privacy-look" => snap.privacy_look = crate::privacy_look::CoverLook::parse(value),
                    _ => return None,
                }
            }
            _ => return None,
        }
        drop(snap);
        self.sh.changed();
        Some(answer)
    }

    /// Goes into another computer with a code or a password, on a thread;
    /// `take_visit` tells how it went. Does nothing while one is under way.
    pub fn start_visit(&self, request: VisitRequest) {
        let Some(number) = self.sh.visit.lock().unwrap().begin() else { return };
        self.sh.changed();
        let b = self.clone();
        let started = std::thread::Builder::new().name("visit".into()).spawn(move || {
            let result = b.visit(&request).map_err(|e| VisitFailure::read(&format!("{e:#}")));
            if let (Err(failure), None, Some(device)) = (&result, &request.typed, &request.device)
                && failure.is_wrong_secret
            {
                b.drop_remembered(device);
            }
            if let Ok(visited) = &result
                && b.sh.visit.lock().unwrap().is_current(number)
            {
                b.keep_visit(&request, visited);
            }
            b.sh.visit.lock().unwrap().finish(number, result);
            b.sh.changed();
        });
        if let Err(e) = started {
            self.sh.visit.lock().unwrap().finish(number, Err(VisitFailure::read(&e.to_string())));
        }
    }

    pub fn is_visiting(&self) -> bool {
        self.sh.visit.lock().unwrap().is_running()
    }

    pub fn take_visit(&self) -> Option<Result<Visited, VisitFailure>> {
        self.sh.visit.lock().unwrap().take()
    }

    /// The answer of the one under way is not wanted any more.
    pub fn cancel_visit(&self) {
        self.sh.visit.lock().unwrap().cancel();
        self.sh.changed();
    }

    fn visit(&self, request: &VisitRequest) -> Result<Visited> {
        let typed = match (&request.typed, request.device) {
            (Some(typed), _) => typed.clone(),
            (None, Some(device)) => self.sh.vault.read(&device)?.unwrap_or_default(),
            (None, None) => String::new(),
        };
        anyhow::ensure!(
            !typed.is_empty(),
            "{}",
            crate::i18n::tr("请输入验证码或固定密码", "Enter the code or the password")
        );
        if PREVIEW {
            return preview_visit(&request.target, &typed);
        }
        let answer = self.sh.request(&format!("visit\t{}\t{typed}", request.target.replace(['\t', '\r', '\n'], " ")))?;
        self.refresh();
        visit::parse_visited(&answer).with_context(|| format!("bad answer: {answer}"))
    }

    /// Notes the computer among the recent ones, and its password if the user wants that.
    fn keep_visit(&self, request: &VisitRequest, visited: &Visited) {
        let id = visited.device;
        let has_saved = request.typed.is_none() && visited.is_password;
        let mut is_remembered = has_saved;
        if let Some(typed) = request.typed.as_ref().filter(|_| request.should_remember && visited.is_password) {
            match self.sh.vault.save(&id, typed.trim()) {
                Ok(()) => is_remembered = true,
                Err(e) => {
                    log!("lobby: remember the password: {e:#}");
                    let text = crate::i18n::tr("没能记住固定密码，下次需要重新输入", "The password could not be remembered; type it again next time");
                    self.sh.note(Tone::Warn, text);
                }
            }
        }
        let (platform, form) = self
            .snap()
            .devs
            .iter()
            .find(|d| d.id == id)
            .map_or((rc_proto::proto::PLATFORM_PC, 0), |d| (d.platform, d.form));
        let seen_at = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map_or(0, |d| d.as_secs());
        let mut recents = self.sh.recents.lock().unwrap();
        // Coming in with a code does not take away the password remembered earlier.
        is_remembered |= recents.items().iter().any(|r| r.device == id && r.is_remembered);
        let recent = Recent { device: id, name: visited.name.clone(), platform, form, seen_at, is_remembered };
        match recents.record(recent) {
            Ok(dropped) => {
                for old in dropped {
                    self.forget_password(&old);
                }
            }
            Err(e) => log!("lobby: recent computers: {e:#}"),
        }
    }

    fn forget_password(&self, device: &EndpointId) {
        if let Err(e) = self.sh.vault.remove(device) {
            log!("lobby: forget the password: {e:#}");
        }
    }

    pub fn recents(&self) -> Vec<Recent> {
        self.sh.recents.lock().unwrap().items().to_vec()
    }

    /// Takes a computer off the recent ones, with its remembered password.
    pub fn forget_recent(&self, device: &EndpointId) {
        self.forget_password(device);
        if let Err(e) = self.sh.recents.lock().unwrap().remove(device) {
            log!("lobby: recent computers: {e:#}");
        }
        self.sh.changed();
    }

    /// The remembered password does not let us in any more: the next try asks for one.
    fn drop_remembered(&self, device: &EndpointId) {
        self.forget_password(device);
        if let Err(e) = self.sh.recents.lock().unwrap().set_remembered(device, false) {
            log!("lobby: recent computers: {e:#}");
        }
        self.sh.changed();
    }

    /// Runs `line` on a thread; `job` tells how it went.
    pub fn start_job(&self, line: String) {
        let what = line.split('\t').next().unwrap_or("").to_string();
        *self.sh.job.lock().unwrap() = Some(Job { what, answer: None });
        self.sh.changed();
        let b = self.clone();
        let r = std::thread::Builder::new().name("job".into()).spawn(move || {
            b.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
            let r = b.sh.request(&line).map_err(|e| format!("{e:#}"));
            if let Some(j) = b.sh.job.lock().unwrap().as_mut() {
                j.answer = Some(r);
            }
            b.refresh();
        });
        if let Err(e) = r {
            *self.sh.job.lock().unwrap() = None;
            self.sh.note(Tone::Err, format!("{e}"));
        }
    }

    pub fn job(&self) -> Option<Job> {
        self.sh.job.lock().unwrap().clone()
    }

    pub fn clear_job(&self) {
        let mut j = self.sh.job.lock().unwrap();
        if j.as_ref().is_some_and(|j| j.answer.is_some()) {
            *j = None;
        }
    }

    pub fn defer_undoable(&self, id: u64, item: Undoable) {
        self.sh.undoables.lock().unwrap().push((id, item));
    }

    pub fn cancel_undoable(&self, id: u64) {
        self.sh.undoables.lock().unwrap().retain(|(p, _)| *p != id);
    }

    pub fn commit_undoable(&self, id: u64) {
        let item = {
            let mut u = self.sh.undoables.lock().unwrap();
            u.iter().position(|(p, _)| *p == id).map(|i| u.remove(i).1)
        };
        if let Some(what) = item {
            self.carry_out_undoable(what);
        }
    }

    pub fn flush_undoables(&self) {
        let items = std::mem::take(&mut *self.sh.undoables.lock().unwrap());
        for (_, what) in items {
            self.carry_out_undoable(what);
        }
    }

    pub fn has_pending_relay(&self, url: &str) -> bool {
        self.sh.undoables.lock().unwrap().iter().any(|(_, w)| matches!(w, Undoable::Relay(u) if u == url))
    }

    fn carry_out_undoable(&self, what: Undoable) {
        match what {
            Undoable::Relay(url) => self.act(&format!("relay-remove\t{url}")),
        }
    }

    #[cfg(target_os = "macos")]
    pub(super) fn set_wake_display_on_connect(&self, on: bool) {
        if PREVIEW {
            self.sh.snap.lock().unwrap().wake_display_on_connect = on;
            self.sh.changed();
            return;
        }
        self.act(&format!("set\twake-display\t{}", on as u8));
    }

    pub fn set_language(&self, lang: crate::i18n::LangPref) {
        crate::i18n::set_pref(lang);
        if PREVIEW {
            self.sh.snap.lock().unwrap().language = lang;
            self.sh.changed();
            return;
        }
        self.act(&format!("set-language\t{}", lang.as_str()));
    }

    pub fn set_theme(&self, pref: crate::theme::ThemePref) {
        if crate::theme::set_pref(pref) {
            super::host::refresh_frame();
        }
        if PREVIEW {
            self.sh.snap.lock().unwrap().theme = pref;
            self.sh.changed();
            return;
        }
        self.act(&format!("set-theme\t{}", pref.as_str()));
    }

    /// Takes a new snapshot now rather than at the next poll.
    fn refresh(&self) {
        let seq = self.sh.snap_gen.fetch_add(1, Ordering::SeqCst) + 1;
        let ask = self.sh.snapshot_query();
        if let Ok(t) = self.sh.request(&ask) {
            let (s, has_lang, has_theme) = parse_snap(&t);
            let mut cur = self.sh.snap.lock().unwrap();
            if self.sh.snap_gen.load(Ordering::SeqCst) == seq {
                if has_lang {
                    crate::i18n::set_pref(s.language);
                }
                if has_theme && crate::theme::set_pref(s.theme) {
                    super::host::refresh_frame();
                }
                *cur = s;
            }
        }
        self.sh.changed();
    }

    /// Opens a session window to `id` (one per device).
    pub fn control(&self, id: EndpointId, name: &str) {
        if PREVIEW {
            let Ok(exe) = std::env::current_exe() else { return };
            let mut cmd = std::process::Command::new(exe);
            cmd.arg("preview-view").arg("--name").arg(name);
            if name.contains("无头") {
                cmd.arg("--no-display");
            }
            cmd.env("RC_PREVIEW_THEME", if crate::theme::light() { "light" } else { "dark" });
            if let Err(e) = cmd.spawn() {
                self.sh.note(Tone::Err, format!("{e}"));
            }
            return;
        }
        let click_at = Instant::now();
        {
            let mut s = self.sh.sessions.lock().unwrap();
            if s.contains_key(&id) {
                return;
            }
            s.insert(
                id,
                SessionEntry {
                    name: name.to_string(),
                    state: SessionState::Connecting,
                    since: click_at,
                    route: None,
                    child_pid: None,
                    cancelled: false,
                    files: None,
                },
            );
        }
        self.sh.changed();
        let sh = self.sh.clone();
        let name = name.to_string();
        let r = std::thread::Builder::new().name("session".into()).spawn(move || {
            if let Err(e) = session(&sh, id, &name, click_at) {
                let msg = if crate::i18n::is_en() {
                    format!("Could not control \"{name}\": {e:#}")
                } else {
                    format!("无法控制「{name}」：{e:#}")
                };
                sh.note(Tone::Err, msg);
            }
            sh.sessions.lock().unwrap().remove(&id);
            sh.changed();
        });
        if let Err(e) = r {
            self.sh.sessions.lock().unwrap().remove(&id);
            self.sh.changed();
            self.sh.note(Tone::Err, format!("{e}"));
        }
    }

    pub fn cancel_control(&self, id: EndpointId) {
        let pid = {
            let mut s = self.sh.sessions.lock().unwrap();
            let Some(e) = s.get_mut(&id) else { return };
            e.cancelled = true;
            e.child_pid.take()
        };
        #[cfg(windows)]
        if let Some(pid) = pid {
            use windows::Win32::{
                Foundation::CloseHandle,
                System::Threading::{OpenProcess, PROCESS_TERMINATE, TerminateProcess},
            };
            unsafe {
                if let Ok(h) = OpenProcess(PROCESS_TERMINATE, false, pid) {
                    let _ = TerminateProcess(h, 0);
                    let _ = CloseHandle(h);
                }
            }
        }
        #[cfg(not(windows))]
        if let Some(pid) = pid {
            unsafe { libc::kill(pid as i32, libc::SIGTERM) };
        }
        self.sh.changed();
    }

    /// Installs (`true`) or removes the service: one UAC prompt.
    pub fn service(&self, install: bool) {
        self.start_service_setup(install, None);
    }

    pub fn service_after_deploy(&self, receipt: crate::deploy::DeployReceipt) {
        self.start_service_setup(true, Some(receipt));
    }

    fn start_service_setup(&self, install: bool, receipt: Option<crate::deploy::DeployReceipt>) {
        if PREVIEW {
            return self.preview_only();
        }
        *self.sh.busy.lock().unwrap() = Some(
            if install {
                crate::i18n::tr(
                    "正在安装后台服务，请在系统授权弹窗中点击「是」",
                    "Installing background service — click \"Yes\" in the UAC prompt",
                )
            } else {
                crate::i18n::tr(
                    "正在卸载后台服务，请在系统授权弹窗中点击「是」",
                    "Uninstalling background service — click \"Yes\" in the UAC prompt",
                )
            }
            .into(),
        );
        self.sh.changed();
        let sh = self.sh.clone();
        let _ = std::thread::Builder::new().name("service-setup".into()).spawn(move || {
            if install {
                // The service goes online with this computer's device key: this
                // process must be offline first.
                sh.stop_local_handoff();
            }
            let update = install && install::service_running().is_some();
            let r = run_elevated(install, &sh.key).and_then(|msg| {
                if let Some(receipt) = receipt {
                    crate::deploy::ensure_running().context("deploy.toml retained for retry")?;
                    receipt.finish()?;
                }
                Ok(msg)
            });
            match r {
                Ok(_) if update => sh.note(
                    Tone::Ok,
                    crate::i18n::tr("后台服务已切换至此版本", "Background service updated to use this executable"),
                ),
                Ok(t) => sh.note(Tone::Ok, t),
                Err(e) => {
                    let msg = if crate::i18n::is_en() {
                        format!("{} failed: {e:#}", if install { "Install" } else { "Uninstall" })
                    } else {
                        format!("{}失败：{e:#}", if install { "安装" } else { "卸载" })
                    };
                    sh.note(Tone::Err, msg);
                }
            }
            if !install {
                sh.stop_local();
                *sh.mode.lock().unwrap() = Mode::Off;
            }
            sh.refresh_service_cache();
            *sh.busy.lock().unwrap() = None;
            sh.changed();
        });
    }

    pub fn service_installed(&self) -> bool {
        self.sh.service_installed.load(Ordering::SeqCst)
    }

    pub fn service_other(&self) -> bool {
        self.sh.service_other.load(Ordering::SeqCst)
    }

    pub fn retired(&self) -> bool {
        self.sh.retired.load(Ordering::SeqCst)
    }

    pub fn service_missing(&self) -> bool {
        self.sh.service_missing.load(Ordering::SeqCst)
    }

    pub fn is_exporting(&self) -> bool {
        self.sh.exporting.load(Ordering::SeqCst)
    }

    /// Saves the logs and settings without names, addresses and codes, and shows the file in its folder.
    /// `network_report`: the last network check, if there was one.
    pub fn export_diagnostics(&self, network_report: Option<String>) {
        if PREVIEW {
            return self.preview_only();
        }
        if self.sh.exporting.swap(true, Ordering::SeqCst) {
            return;
        }
        self.sh.changed();
        let b = self.clone();
        let spawned = std::thread::Builder::new().name("diagnostics".into()).spawn(move || {
            let snap = b.snap();
            // Only administrators can open the service's log; the service hands out the end of it.
            let service_log = snap.service.then(|| b.sh.request("log\t5000").unwrap_or_else(|e| format!("({e:#})")));
            let material = Material {
                data_dir: crate::store::data_dir(&b.sh.key),
                snap,
                recents: b.recents(),
                network_report,
                service_log,
            };
            match diagnostics::export(&material).and_then(|path| diagnostics::reveal(&path)) {
                Ok(()) => b.sh.note(Tone::Ok, crate::i18n::tr("诊断包已保存到本机", "Diagnostics saved on this computer")),
                Err(e) => b.sh.note(Tone::Err, format!("{}: {e:#}", crate::i18n::tr("导出诊断包失败", "Export failed"))),
            }
            b.sh.exporting.store(false, Ordering::SeqCst);
            b.sh.changed();
        });
        if let Err(e) = spawned {
            self.sh.exporting.store(false, Ordering::SeqCst);
            self.sh.note(Tone::Err, e.to_string());
        }
    }

    /// Shows the licenses of the third-party code in the system's text editor.
    pub fn open_licenses(&self) {
        if PREVIEW {
            return self.preview_only();
        }
        if let Err(e) = super::licenses::open(&crate::store::data_dir(&self.sh.key)) {
            self.sh.note(Tone::Err, format!("{e:#}"));
        }
    }

    pub fn vdisplay_busy(&self) -> bool {
        self.sh.vdisplay_busy.load(Ordering::SeqCst)
    }

    pub fn vdisplay_add(&self, width: u16, height: u16, hz: u16) {
        if self.sh.vdisplay_busy.swap(true, Ordering::SeqCst) {
            return;
        }
        let b = self.clone();
        b.sh.changed();
        let _ = std::thread::Builder::new().name("vdisplay-add".into()).spawn(move || {
            b.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
            if let Err(e) = b.sh.request(&format!("vdisplay-add\t{width}\t{height}\t{hz}")) {
                b.sh.note(Tone::Err, format!("{e:#}"));
            }
            b.sh.vdisplay_busy.store(false, Ordering::SeqCst);
            b.refresh();
        });
    }

    pub fn vdisplay_close(&self, id: String) {
        self.vdisplay_layout_request(format!("vdisplay-close\t{id}"));
    }

    pub fn vdisplay_recover_failed(&self) -> bool {
        self.sh.vdisplay_recover_failed.load(Ordering::SeqCst)
    }

    pub fn vdisplay_recover(&self, accept_current: bool) {
        let request = if accept_current { "vdisplay-recover\taccept" } else { "vdisplay-recover" };
        self.vdisplay_layout_request(request.into());
    }

    fn vdisplay_layout_request(&self, request: String) {
        if self.sh.vdisplay_busy.swap(true, Ordering::SeqCst) {
            return;
        }
        let b = self.clone();
        b.sh.changed();
        if let Err(e) = std::thread::Builder::new().name("vdisplay-layout".into()).spawn(move || {
            b.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
            let result = b.sh.request(&request);
            if request == "vdisplay-recover" || (request == "vdisplay-recover\taccept" && result.is_ok()) {
                b.sh.vdisplay_recover_failed.store(result.is_err(), Ordering::SeqCst);
            }
            if let Err(e) = result {
                b.sh.note(Tone::Err, format!("{e:#}"));
            }
            b.sh.vdisplay_busy.store(false, Ordering::SeqCst);
            b.refresh();
        }) {
            self.sh.vdisplay_busy.store(false, Ordering::SeqCst);
            self.sh.note(Tone::Err, e.to_string());
        }
    }

    pub fn vdisplay_driver(&self, install: bool, service_running: bool) {
        if PREVIEW {
            return self.preview_only();
        }
        if self.sh.vdisplay_busy.swap(true, Ordering::SeqCst) {
            return;
        }
        let b = self.clone();
        b.sh.changed();
        let _ = std::thread::Builder::new().name("vdisplay-driver".into()).spawn(move || {
            b.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
            let res = if service_running || crate::vdisplay_driver::is_elevated() {
                let cmd = if install { "vdisplay-install" } else { "vdisplay-uninstall" };
                b.sh.request(cmd).map(|_| ())
            } else if install {
                crate::vdisplay_driver::check_install_supported()
                    .and_then(|()| run_elevated_vdisplay(true, &b.sh.key))
            } else {
                run_elevated_vdisplay(false, &b.sh.key)
            };
            match res {
                Ok(()) => {
                    let msg = if install {
                        crate::i18n::tr("虚拟屏驱动已安装", "Virtual display driver installed")
                    } else {
                        crate::i18n::tr("虚拟屏驱动已卸载", "Virtual display driver uninstalled")
                    };
                    b.sh.note(Tone::Ok, msg);
                }
                Err(e) => {
                    b.sh.note(Tone::Err, format!("{e:#}"));
                }
            }
            b.sh.vdisplay_busy.store(false, Ordering::SeqCst);
            b.refresh();
        });
    }

    /// The window shows (`true`) or went to the tray. Hidden, it does not
    /// count as open: connection codes are void and the temporary devices
    /// forgotten, as when it closed before there was a tray.
    pub fn set_visible(&self, on: bool) {
        if self.sh.visible.swap(on, Ordering::SeqCst) == on {
            return;
        }
        self.sh.snap_gen.fetch_add(1, Ordering::SeqCst);
        if on {
            self.sh.shown.fetch_add(1, Ordering::SeqCst);
        } else {
            let _ = self.sh.request(&format!("lobby-closed\t{}", self.sh.window_id()));
        }
        self.refresh();
    }

    /// 退出 in the tray: offline until the lobby is opened again. The
    /// service stops too (it starts again with the lobby, or with Windows),
    /// so nothing runs the exe any more.
    pub fn quit(&self) {
        self.flush_undoables();
        let remote = matches!(*self.sh.mode.lock().unwrap(), Mode::Remote(_));
        self.goodbye(net::CLOSE_STOPPED);
        if remote {
            *self.sh.busy.lock().unwrap() = Some(crate::i18n::tr("正在退出", "Quitting…").into());
            match install::stop_service_now() {
                Ok(()) => log!("lobby: quit: the service stopped"),
                Err(e) => log!("lobby: quit: stopping the service: {e:#}"),
            }
        }
        crate::goaway::done();
        std::process::exit(0);
    }

    /// The node downloads and installs the newer version; `Snap::update` follows it.
    pub fn start_update(&self) {
        self.flush_undoables();
        self.act("update-start");
    }

    /// The window closes: sessions hosted here end with `code` (the
    /// service's go on). The service forgets the temporary devices now
    /// instead of when the snapshots stop coming.
    pub fn goodbye(&self, code: u32) {
        let node = match &*self.sh.mode.lock().unwrap() {
            Mode::Local(n, _) => Some(n.clone()),
            Mode::Remote(_) => {
                let _ = crate::pipe::call(node::PIPE, &format!("lobby-closed\t{}", self.sh.window_id()), Duration::from_secs(1));
                None
            }
            Mode::Off => None,
        };
        if let Some(n) = node {
            self.sh.rt.block_on(n.goodbye(code));
        }
    }
}

/// Whether the service runs, starting it first if it is installed but
/// stopped (it was not set to start with the computer).
fn service_up() -> bool {
    match install::service_running() {
        Some(true) => true,
        Some(false) => {
            if let Err(e) = install::start_service() {
                log!("lobby: starting the service: {e:#}");
                return false;
            }
            log!("lobby: started the service");
            let t = Instant::now();
            while t.elapsed() < Duration::from_secs(5) {
                if install::service_running() == Some(true) {
                    return true;
                }
                std::thread::sleep(Duration::from_millis(100));
            }
            false
        }
        None => false,
    }
}

#[cfg(windows)]
fn my_session() -> u32 {
    let mut s = 0u32;
    unsafe {
        let _ = windows::Win32::System::RemoteDesktop::ProcessIdToSessionId(
            windows::Win32::System::Threading::GetCurrentProcessId(),
            &mut s,
        );
    }
    s
}

/// macOS: the node's socket is named after the user (as `node::my_session`).
#[cfg(not(windows))]
fn my_session() -> u32 {
    unsafe { libc::getuid() }
}

fn hex(b: &[u8]) -> String {
    b.iter().map(|x| format!("{x:02x}")).collect()
}

/// Keep the most recent two lobby attempts for a device. Do not truncate the
/// current file: a successful retry used to destroy the only record of failure.
pub(super) fn open_session_log(latest: &Path) -> std::io::Result<std::fs::File> {
    use std::io::ErrorKind;
    let previous = latest.with_extension("previous.log");
    for _ in 0..4 {
        match std::fs::File::create_new(latest) {
            Err(e) if e.kind() == ErrorKind::AlreadyExists => {}
            result => return result,
        }
        match std::fs::symlink_metadata(latest) {
            Err(e) if e.kind() == ErrorKind::NotFound => continue,
            Ok(m) if m.is_file() => {}
            Ok(_) => return Err(std::io::Error::other("session log is not a regular file")),
            Err(e) => return Err(e),
        }
        // Two lobby processes may race. Each new writer gets its own handle;
        // if the other process just moved the file, retry without truncating it.
        match std::fs::rename(latest, &previous) {
            Err(e) if e.kind() == ErrorKind::NotFound => {}
            result => result?,
        }
    }
    std::fs::File::create_new(latest)
}

fn parse_session_route(text: &str) -> Option<SessionRoute> {
    let (kind_str, rtt_str) = text.split_once('\t')?;
    let path = match kind_str {
        "none" => PathKind::None,
        "direct" => PathKind::Direct,
        "relay" => PathKind::Relay,
        "public" => PathKind::Public,
        _ => return None,
    };
    let rtt_tenths_ms = if path == PathKind::None || rtt_str == "-" {
        None
    } else {
        rtt_str
            .parse::<f64>()
            .ok()
            .filter(|v| v.is_finite() && *v > 0.0)
            .map(|v| (v * 10.0).round().max(1.0) as u32)
    };
    Some(SessionRoute { path, rtt_tenths_ms })
}

fn format_startup_ledger(device: &str, text: &str, click_to_frame_ms: u64) -> Option<String> {
    let f: Vec<&str> = text.split('\t').collect();
    if f.len() < 7 {
        return None;
    }
    let dial_ms: u64 = f[0].parse().ok()?;
    let conn_to_frame_ms: u64 = f[1].parse().ok()?;
    let viewer_total_ms: u64 = f[2].parse().ok()?;
    let init_path = f[3];
    let init_rtt = if f[4] == "-" { "pending".to_string() } else { format!("{} ms", f[4]) };
    let frame_path = f[5];
    let frame_rtt = if f[6] == "-" { "pending".to_string() } else { format!("{} ms", f[6]) };
    let flags = f.get(7).copied().unwrap_or("");
    let launch_est_ms = click_to_frame_ms.saturating_sub(viewer_total_ms);
    let flags_part = if flags.is_empty() {
        String::new()
    } else {
        format!(", flags={flags}")
    };
    Some(format!(
        "lobby: startup ledger for {device}: launch_est={launch_est_ms} ms, dial={dial_ms} ms, conn_to_frame={conn_to_frame_ms} ms, click_to_frame={click_to_frame_ms} ms, init={init_path} ({init_rtt}), frame={frame_path} ({frame_rtt}){flags_part}"
    ))
}

#[cfg(windows)]
fn start_hevc_probe(cache: Arc<std::sync::OnceLock<u8>>) {
    let worker = std::thread::Builder::new().name("lobby-hevc-probe".into()).spawn(move || {
        let result = std::panic::catch_unwind(|| {
            crate::mf::init_thread()?;
            let gpu = crate::gpu::Gpu::default_adapter()?;
            crate::decode::Decoder::probe_hevc_caps(&gpu.device)
        });
        match result {
            Ok(Ok(caps)) if caps > 0 => { cache.set(caps).expect("single lobby HEVC probe"); }
            Ok(Ok(_)) => log!("lobby: no HEVC capabilities to cache"),
            Ok(Err(e)) => log!("lobby: HEVC probe unavailable ({e:#}); viewers will probe"),
            Err(_) => log!("lobby: HEVC probe panicked; viewers will probe"),
        }
    });
    if let Err(e) = worker {
        log!("lobby: couldn't start HEVC probe ({e}); viewers will probe");
    }
}

#[cfg(windows)]
fn cached_hevc_hint(caps: Option<&u8>, extra: &[String]) -> Option<u8> {
    if extra.iter().any(|a| a == "--hevc-caps" || a.starts_with("--hevc-caps=")) {
        None
    } else {
        caps.copied()
    }
}

/// Runs `view` with a session key of its own and the node's proof for it,
/// following its `@status` lines. Errors are what the user is told.
fn session(sh: &Arc<Sh>, id: EndpointId, name: &str, click_at: Instant) -> Result<()> {
    #[cfg(windows)]
    use std::os::windows::process::CommandExt;
    let dial = sh.request(&format!("dial\t{id}"))?;
    let f: Vec<&str> = dial.split('\t').collect();
    let list = |i: usize| -> Vec<String> {
        f.get(i).map_or(Vec::new(), |s| s.split(',').filter(|x| !x.is_empty()).map(String::from).collect())
    };
    let (addrs, via) = (list(0), list(1));
    let own = f.get(2).copied().unwrap_or("");
    let public = f.get(3) != Some(&"0");
    let session_key = SecretKey::generate();
    let proof = sh.request(&format!("proof\t{}", session_key.public()))?;
    let mut args: Vec<String> = vec!["view".into(), id.to_string(), "--name".into(), name.into(), "--proof-stdin".into()];
    if sh.snap.lock().unwrap().devs.iter().any(|d| d.id == id && d.can_browse()) {
        args.push("--browse-files".into());
    }
    for a in &addrs {
        args.extend(["--addr".into(), a.clone()]);
    }
    for v in &via {
        args.extend(["--via".into(), v.clone()]);
    }
    for r in own.split(',').filter(|r| !r.is_empty()) {
        args.extend(["--relay".into(), r.into()]);
    }
    if !public {
        args.push("--no-public".into());
    }
    #[cfg(windows)]
    if let Some(caps) = cached_hevc_hint(sh.hevc_caps.get(), &sh.view_args) {
        args.extend(["--hevc-caps".into(), caps.to_string()]);
    }
    args.extend(sh.view_args.iter().cloned());
    let log_path = sh.key.with_file_name(format!("session-{}.log", id.fmt_short()));
    let shown: Vec<&str> = args.iter().map(String::as_str).filter(|arg| *arg != name).collect();
    log!("lobby: session to {}: {}", id.fmt_short(), shown.join(" "));
    if sh.sessions.lock().unwrap().get(&id).is_some_and(|e| e.cancelled) {
        return Ok(());
    }
    let (mut log_file, child_stderr) = match open_session_log(&log_path).and_then(|file| {
        let stderr = file.try_clone()?;
        Ok((file, stderr))
    }) {
        Ok((file, stderr)) => (Some(file), std::process::Stdio::from(stderr)),
        Err(e) => {
            // For example, an external log viewer may hold the old file without
            // delete sharing. Never erase it or prevent the connection for this.
            log!("lobby: could not open {}: {e}", log_path.display());
            (None, std::process::Stdio::null())
        }
    };
    #[cfg(windows)]
    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    let mut cmd = std::process::Command::new(install::live_exe()?);
    cmd.args(&args);
    if !sh.view_args.iter().any(|x| x == "--key" || x.starts_with("--key=")) {
        cmd.arg("--key").arg(&sh.key);
    }
    cmd.stdin(std::process::Stdio::piped())
        .stdout(std::process::Stdio::piped())
        .stderr(child_stderr);
    #[cfg(windows)]
    cmd.creation_flags(CREATE_NO_WINDOW);
    let mut child = cmd.spawn()?;
    {
        let mut s = sh.sessions.lock().unwrap();
        if let Some(e) = s.get_mut(&id) {
            if e.cancelled {
                drop(s);
                let _ = child.kill();
                let _ = child.wait();
                return Ok(());
            }
            e.child_pid = Some(child.id());
        }
    }
    #[cfg(windows)]
    unsafe {
        let _ = windows::Win32::UI::WindowsAndMessaging::AllowSetForegroundWindow(child.id());
    }
    {
        let mut stdin = child.stdin.take().expect("piped");
        writeln!(stdin, "{}\n{proof}", hex(&session_key.to_bytes()))?;
        if let Some(e) = sh.sessions.lock().unwrap().get_mut(&id) {
            e.files = Some(SessionFiles::new(stdin));
        }
    }
    let out = child.stdout.take().expect("piped");
    let t = Instant::now();
    let mut ending: Option<Result<(), String>> = None;
    let mut first_frame_logged = false;
    for line in std::io::BufReader::new(out).lines() {
        let Ok(line) = line else { break };
        // Not in the log: it holds local paths.
        if let Some(list) = line.strip_prefix(crate::view::send_files::REQUEST) {
            sh.send_from_session(id, list);
            continue;
        }
        if line == crate::view::send_files::BROWSE_REQUEST {
            sh.open_transfer(id, name);
            continue;
        }
        if let Some(file) = &mut log_file {
            let _ = writeln!(file, "{}", crate::log_address::hide_addresses(&line));
        }
        let Some(st) = line.strip_prefix("@status ") else { continue };
        let (word, text) = st.split_once('\t').unwrap_or((st, ""));
        if word == "first_frame" {
            if !first_frame_logged {
                first_frame_logged = true;
                #[cfg(target_os = "macos")]
                super::host::hand_front_to(child.id());
                if let Some(ledger) = format_startup_ledger(&id.fmt_short().to_string(), text, click_at.elapsed().as_millis() as u64) {
                    log!("{ledger}");
                    if let Some(file) = &mut log_file {
                        let _ = writeln!(file, "{ledger}");
                    }
                }
            }
            continue;
        }
        if word == "route" {
            if let Some(route) = parse_session_route(text) {
                let mut changed = false;
                if let Some(e) = sh.sessions.lock().unwrap().get_mut(&id)
                    && e.route != Some(route)
                {
                    e.route = Some(route);
                    changed = true;
                }
                if changed {
                    sh.changed();
                }
            }
            continue;
        }
        let state = match word {
            "connecting" => Some(SessionState::Connecting),
            "waiting" => Some(SessionState::Waiting),
            "connected" | "resumed" => Some(SessionState::Connected),
            "paused" => Some(SessionState::Paused),
            "failed" => {
                ending = Some(Err(text.to_string()));
                None
            }
            "closed" => {
                ending = Some(Ok(()));
                if !text.is_empty() {
                    let msg = if crate::i18n::is_en() {
                        format!("Disconnected from \"{name}\": {text}")
                    } else {
                        format!("已和「{name}」断开：{text}")
                    };
                    sh.note(Tone::Warn, msg);
                }
                None
            }
            _ => None,
        };
        if let Some(s) = state {
            if let Some(e) = sh.sessions.lock().unwrap().get_mut(&id) {
                e.state = s;
                e.since = Instant::now();
                if s == SessionState::Connecting {
                    e.route = None;
                }
            }
            sh.changed();
        }
    }
    let status = child.wait()?;
    log!("lobby: session to {} ended after {:.1} s ({status})", id.fmt_short(), t.elapsed().as_secs_f64());
    if sh.sessions.lock().unwrap().get(&id).is_some_and(|e| e.cancelled) {
        return Ok(());
    }
    match ending {
        Some(Err(e)) => Err(anyhow!("{e}")),
        None if !status.success() && log_file.is_none() => Err(anyhow!(
            "{} ({status})", crate::i18n::tr("会话窗口异常退出，无法写入会话日志", "Session window exited unexpectedly; could not write session log")
        )),
        None if !status.success() => Err(anyhow!(
            "{}",
            if crate::i18n::is_en() {
                format!("Session window exited unexpectedly ({status}); see {}", log_path.display())
            } else {
                format!("会话窗口异常退出（{status}），详情见 {}", log_path.display())
            }
        )),
        _ => Ok(()),
    }
}

/// Runs `vdisplay install` or `vdisplay uninstall` elevated (when service is not running).
#[cfg(windows)]
fn run_elevated_vdisplay(install: bool, key: &Path) -> Result<()> {
    use windows::{
        Win32::{
            Foundation::CloseHandle,
            System::Threading::{GetExitCodeProcess, INFINITE, WaitForSingleObject},
            UI::{
                Shell::{SEE_MASK_NOCLOSEPROCESS, SHELLEXECUTEINFOW, ShellExecuteExW},
                WindowsAndMessaging::SW_HIDE,
            },
        },
        core::{HSTRING, w},
    };
    let exe = install::live_exe()?;
    let sub = if install { "install" } else { "uninstall" };
    let params = format!("vdisplay {sub} --key \"{}\"", key.display());
    let (file, params) = (HSTRING::from(exe.as_os_str()), HSTRING::from(params));
    let mut info = SHELLEXECUTEINFOW {
        cbSize: size_of::<SHELLEXECUTEINFOW>() as u32,
        fMask: SEE_MASK_NOCLOSEPROCESS,
        lpVerb: w!("runas"),
        lpFile: windows::core::PCWSTR(file.as_ptr()),
        lpParameters: windows::core::PCWSTR(params.as_ptr()),
        nShow: SW_HIDE.0,
        ..Default::default()
    };
    let code = unsafe {
        ShellExecuteExW(&mut info).map_err(|e: windows::core::Error| {
            if e.code().0 as u32 == 0x8007_04C7 {
                anyhow!("{}", crate::i18n::tr("已取消管理员授权", "Administrator prompt was cancelled"))
            } else {
                anyhow!("{e}")
            }
        })?;
        WaitForSingleObject(info.hProcess, INFINITE);
        let mut code = 1u32;
        let _ = GetExitCodeProcess(info.hProcess, &mut code);
        let _ = CloseHandle(info.hProcess);
        code
    };
    if code != 0 {
        return Err(anyhow!(
            "{}",
            if crate::i18n::is_en() {
                format!("Driver {sub} exited with code {code}")
            } else {
                format!("驱动{}失败（退出码 {code}）", if install { "安装" } else { "卸载" })
            }
        ));
    }
    Ok(())
}

/// Runs install-service / uninstall-service elevated (one UAC prompt) and
/// returns what to tell the user.
#[cfg(windows)]
fn run_elevated(install: bool, key: &Path) -> Result<String> {
    use windows::{
        Win32::{
            Foundation::CloseHandle,
            System::Threading::{GetExitCodeProcess, INFINITE, WaitForSingleObject},
            UI::{
                Shell::{SEE_MASK_NOCLOSEPROCESS, SHELLEXECUTEINFOW, ShellExecuteExW},
                WindowsAndMessaging::SW_HIDE,
            },
        },
        core::{HSTRING, w},
    };
    let report = key.with_file_name("service-setup.log");
    let _ = std::fs::remove_file(&report);
    let exe = install::live_exe()?;
    if install && install::retired_image(&exe) {
        anyhow::bail!("cannot reinstall from a retired update backup");
    }
    let params = format!(
        "{} --from-lobby \"{}\" --lobby-pid {}",
        if install { "install-service" } else { "uninstall-service" },
        key.display(),
        std::process::id()
    );
    let (file, params) = (HSTRING::from(exe.as_os_str()), HSTRING::from(params));
    let mut info = SHELLEXECUTEINFOW {
        cbSize: size_of::<SHELLEXECUTEINFOW>() as u32,
        fMask: SEE_MASK_NOCLOSEPROCESS,
        lpVerb: w!("runas"),
        lpFile: windows::core::PCWSTR(file.as_ptr()),
        lpParameters: windows::core::PCWSTR(params.as_ptr()),
        nShow: SW_HIDE.0,
        ..Default::default()
    };
    let code = unsafe {
        ShellExecuteExW(&mut info).map_err(|e: windows::core::Error| {
            if e.code().0 as u32 == 0x8007_04C7 {
                anyhow!("{}", crate::i18n::tr("已取消管理员授权", "Administrator prompt was cancelled"))
            } else {
                anyhow!("{e}")
            }
        })?;
        WaitForSingleObject(info.hProcess, INFINITE);
        let mut code = 1u32;
        let _ = GetExitCodeProcess(info.hProcess, &mut code);
        let _ = CloseHandle(info.hProcess);
        code
    };
    let out = std::fs::read_to_string(&report).unwrap_or_default();
    log!("{} exit {code}:\n{out}", if install { "install-service" } else { "uninstall-service" });
    if code != 0 {
        let why = out
            .lines()
            .rev()
            .find_map(|l| l.strip_prefix("Error: "))
            .unwrap_or_else(|| crate::i18n::tr("没有输出", "no output"));
        return Err(anyhow!("{why}"));
    }
    Ok(if install {
        crate::i18n::tr("后台服务安装成功", "Background service installed").into()
    } else {
        crate::i18n::tr("后台服务已卸载", "Background service uninstalled").into()
    })
}

/// macOS: no virtual display driver.
#[cfg(not(windows))]
fn run_elevated_vdisplay(_install: bool, _key: &Path) -> Result<()> {
    Err(anyhow!("{}", crate::i18n::tr("macOS 上没有虚拟显示器驱动", "There is no virtual display driver on macOS")))
}

/// macOS: the background service is a launch agent of this user's; no
/// administrator is needed (`service.rs`).
#[cfg(not(windows))]
fn run_elevated(install: bool, key: &Path) -> Result<String> {
    let exe = install::live_exe()?;
    let out = std::process::Command::new(exe)
        .arg(if install { "install-service" } else { "uninstall-service" })
        .arg("--from-lobby")
        .arg(key)
        .arg("--lobby-pid")
        .arg(std::process::id().to_string())
        .output()?;
    let text = String::from_utf8_lossy(&out.stderr).into_owned() + &String::from_utf8_lossy(&out.stdout);
    log!("{} exit {:?}:\n{text}", if install { "install-service" } else { "uninstall-service" }, out.status.code());
    if !out.status.success() {
        let why = text.lines().rev().find_map(|l| l.strip_prefix("Error: ")).unwrap_or_else(|| crate::i18n::tr("没有输出", "no output"));
        return Err(anyhow!("{why}"));
    }
    Ok(if install {
        crate::i18n::tr("后台服务安装成功", "Background service installed").into()
    } else {
        crate::i18n::tr("后台服务已卸载", "Background service uninstalled").into()
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(windows)]
    #[test]
    fn lobby_hevc_hint_needs_a_ready_cache_and_no_user_override() {
        assert_eq!(cached_hevc_hint(None, &[]), None);
        assert_eq!(cached_hevc_hint(Some(&3), &[]), Some(3));
        assert_eq!(cached_hevc_hint(Some(&3), &["--hevc-caps".into(), "1".into()]), None);
        assert_eq!(cached_hevc_hint(Some(&3), &["--hevc-caps=1".into()]), None);
    }

    #[test]
    fn parse_session_route_handles_valid_and_pending_samples() {
        assert_eq!(
            parse_session_route("direct\t3.2"),
            Some(SessionRoute { path: PathKind::Direct, rtt_tenths_ms: Some(32) })
        );
        assert_eq!(
            parse_session_route("relay\t0.4"),
            Some(SessionRoute { path: PathKind::Relay, rtt_tenths_ms: Some(4) })
        );
        assert_eq!(
            parse_session_route("public\t-"),
            Some(SessionRoute { path: PathKind::Public, rtt_tenths_ms: None })
        );
        assert_eq!(
            parse_session_route("none\t12.0"),
            Some(SessionRoute { path: PathKind::None, rtt_tenths_ms: None })
        );
        assert_eq!(parse_session_route("unknown\t5.0"), None);
    }

    #[test]
    fn format_startup_ledger_computes_estimated_launch_and_flags() {
        let line = format_startup_ledger(
            "PC",
            "2460\t3550\t6010\trelay\t1200.0\tdirect\t3.0\twaited_approval",
            6350,
        )
        .unwrap();
        assert!(line.contains("launch_est=340 ms"));
        assert!(line.contains("dial=2460 ms"));
        assert!(line.contains("conn_to_frame=3550 ms"));
        assert!(line.contains("click_to_frame=6350 ms"));
        assert!(line.contains("init=relay (1200.0 ms)"));
        assert!(line.contains("frame=direct (3.0 ms)"));
        assert!(line.contains("flags=waited_approval"));
    }

    #[test]
    fn assist_and_tailscale_lines_are_read() {
        let snap = parse("assist\t1\tK7MP3XQ9\t493 327 013\t1\t1\t600\ntailscale\t1\tRunning\t\t100.64.0.1\ta@example.com\t2027-01-01T00:00:00Z\t\n");
        let assist = AssistSnap {
            allowed: true,
            code: "K7MP3XQ9".into(),
            id: "493 327 013".into(),
            allow_password: true,
            has_password: true,
            pause_secs: 600,
        };
        assert_eq!(snap.assist, assist);
        let tailscale = snap.tailscale.unwrap();
        assert!(tailscale.on && tailscale.problem.is_empty());
        assert_eq!((tailscale.state.as_str(), tailscale.address.as_str()), ("Running", "100.64.0.1"));
        let older = parse("control\t1\t0\t0\n");
        assert_eq!((older.assist, older.tailscale), (AssistSnap::default(), None));
    }

    #[test]
    fn text_send_follows_online_and_trust_changes() {
        let peer = SecretKey::generate().public();
        let mut snap = parse(&format!("dev\t{peer}\t1\t0\tlan\tonline\t0\t0\t0\tPC\t-\n"));
        let device = &mut snap.devs[0];
        assert_eq!(device.send_online(), Some(true));
        device.status = Status::Offline;
        assert_eq!(device.send_online(), None);
        device.auto = true;
        assert_eq!(device.send_online(), Some(false));
        device.listed = false;
        assert_eq!(device.send_online(), None);
        device.status = Status::Online { rtt_ms: 1.0, path: PathKind::from_code(0) };
        assert_eq!(device.send_online(), Some(true));
    }

    #[test]
    fn file_event_keeps_completion_when_a_refresh_replaces_the_snapshot() {
        use crate::files::api::TransferSnapshot;

        let peer = SecretKey::generate().public();
        let mut events = Vec::new();
        queue_file_event(&mut events, FileUiEvent::Jobs { peer, jobs: vec![TransferSnapshot {
            id: 1, label: "file".into(), bytes_done: 1, bytes_total: 1, state: TransferState::Complete,
        }] });
        for _ in 0..2 {
            queue_file_event(&mut events, FileUiEvent::Jobs { peer, jobs: Vec::new() });
        }
        assert!(matches!(&events[..], [FileUiEvent::Jobs { jobs, .. }] if jobs.len() == 1
            && matches!(jobs[0].state, TransferState::Complete)));
        events.clear();
        queue_file_event(&mut events, FileUiEvent::Jobs { peer, jobs: Vec::new() });
        assert!(matches!(&events[..], [FileUiEvent::Jobs { jobs, .. }] if jobs.is_empty()));
    }

    #[test]
    fn session_log_retry_preserves_previous_attempt_and_bounds_history() {
        let dir = std::env::temp_dir().join(format!("rc-session-log-{}", SecretKey::generate().public()));
        std::fs::create_dir(&dir).unwrap();
        let latest = dir.join("session-one.log");
        let previous = latest.with_extension("previous.log");
        let other = dir.join("session-other.log");
        std::fs::write(&other, b"unrelated").unwrap();
        std::fs::write(&latest, b"failed").unwrap(); // Includes logs from an older build.
        let mut retry = open_session_log(&latest).unwrap();
        retry.write_all(b"retry").unwrap();
        assert_eq!(std::fs::read(&previous).unwrap(), b"failed");
        let mut next = open_session_log(&latest).unwrap();
        next.write_all(b"current").unwrap();
        retry.write_all(b"-finished").unwrap(); // Other lobby still holds its own handle.
        drop((retry, next));
        assert_eq!(std::fs::read(&previous).unwrap(), b"retry-finished");
        assert_eq!(std::fs::read(&latest).unwrap(), b"current");
        assert_eq!(std::fs::read(&other).unwrap(), b"unrelated");
        assert_eq!(std::fs::read_dir(&dir).unwrap().count(), 3);

        std::fs::remove_file(&previous).unwrap();
        std::fs::create_dir(&previous).unwrap(); // Never clobber an obstructed archive.
        assert!(open_session_log(&latest).is_err());
        assert_eq!(std::fs::read(&latest).unwrap(), b"current");
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[test]
    fn parse_snap_relay_primary_uses_probe_state_only_when_field_is_absent() {
        let row = "settings\tPC\t\t1\t1\t1\t1\t1\tauto\t0\tauto\t1\tfolder";
        for (field, state, expected) in [
            ("\t1", "wait", true), ("\t1", "fail", true), ("\t0", "home", false),
            ("\t0", "pdown", false), ("", "home", true), ("", "pdown", true), ("", "wait", false),
        ] {
            let s = parse(&format!("{row}{field}\nrelay\thttps://a.test/\t{state}\n"));
            assert_eq!(s.file_save_dir, "folder");
            assert_eq!(s.relay_primary, expected, "{field:?}/{state}");
        }
        assert!(!parse(row).relay_primary);
    }

    #[test]
    fn parse_snap_reads_wake_display_after_relay_primary_and_defaults_on_for_older_helpers() {
        let old = "settings\tHost\t\t1\t1\t0\t1\t0\ten\t0\tauto\t1\t/tmp/files\t0";
        for (suffix, wake) in [("", true), ("\t", true), ("\tbad", true), ("\t0", false), ("\t1", true)] {
            let snap = parse(&format!("{old}{suffix}\n"));
            assert!(!snap.awake);
            assert!(snap.fleet_mode);
            assert_eq!(snap.file_save_dir, "/tmp/files");
            assert_eq!(snap.wake_display_on_connect, wake);
        }
        assert!(parse("settings\tHost\t\t1\t1\t0\t1\t0\ten\t0\tauto\t1\t/tmp/files\n").wake_display_on_connect);
        assert!(!parse("settings\tHost\t\t1\t1\t0\t1\t1\ten\t0\tauto\t0\t\t0\t0\n").wake_display_on_connect);
    }

    #[test]
    fn parse_snap_reads_bypass_proxy_and_older_helpers_never_do_it() {
        let old = "settings\tHost\t\t1\t1\t0\t1\t0\ten\t0\tauto\t1\t/tmp/files\t0\t1\t0\taurora";
        for (suffix, expected) in [("", false), ("\t0", false), ("\t1", true)] {
            assert_eq!(parse(&format!("{old}{suffix}\n")).bypass_proxy, expected, "{suffix:?}");
        }
    }

    #[test]
    fn parse_snap_reads_phone_flag_and_defaults_false_for_older_helpers() {
        let id_phone = SecretKey::from_bytes(&[1u8; 32]).public();
        let id_pc = SecretKey::from_bytes(&[2u8; 32]).public();
        let id_legacy = SecretKey::from_bytes(&[3u8; 32]).public();
        let text = format!(
            "dev\t{id_phone}\t1\t1\t-\tonline\t7.0\t1\t1\tPFEM10\t-\t1\n\
             dev\t{id_pc}\t1\t0\tlan\tonline\t2.0\t1\t1\tLaptop\t-\t0\n\
             dev\t{id_legacy}\t0\t0\tcode\toffline\t0.0\t0\t0\tOldPC\t-\n"
        );
        let snap = parse(&text);
        assert_eq!(snap.devs.len(), 3);
        assert!(snap.devs[0].phone);
        assert!(!snap.devs[1].phone);
        assert!(!snap.devs[2].phone);
    }

    #[test]
    fn recovery_action_requires_pending_layout() {
        assert!(!parse_snap("").0.vdisplay_recovery);
        assert!(parse_snap("vdisplay-recovery\n").0.vdisplay_recovery);
    }

    #[test]
    fn parse_snap_reads_self_form_and_defaults_unknown() {
        let me = SecretKey::from_bytes(&[9u8; 32]).public();
        let with_form = parse(&format!("me\t{me}\t1\t{}\n", rc_proto::proto::FORM_LAPTOP));
        assert_eq!(with_form.form, rc_proto::proto::FORM_LAPTOP);
        assert!(with_form.service);

        let legacy = parse(&format!("me\t{me}\t0\n"));
        assert_eq!(legacy.form, rc_proto::proto::FORM_UNKNOWN);
        assert!(!legacy.service);
    }
}
