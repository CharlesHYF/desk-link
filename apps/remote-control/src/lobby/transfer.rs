/*!
 * 文件传输窗口的进程：连接对方，读取两边的文件夹，记录每次传输
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    collections::HashMap,
    io::{BufRead, BufReader, Write},
    path::{Path, PathBuf},
    process::{Child, ChildStdin, Command, ExitStatus, Stdio},
    sync::{
        Arc, Mutex, MutexGuard, OnceLock, PoisonError,
        mpsc::{Receiver, channel},
    },
    time::{Duration, Instant},
};

use anyhow::{Context as _, Result, ensure};
use clap::Args;
use iroh::{EndpointId, SecretKey};
use rc_proto::files::{Entry, FILES_ALPN, Place};

use crate::{
    files::{
        api::{FileUiEvent, TransferSnapshot, TransferState},
        browse::Listing,
        client::{Browser, FileLink, list_here, places_here},
    },
    log, net,
};

/// 首页写给这个窗口的一行：放到最前面。
const SHOW: &str = "show";
/// 这个窗口写给首页的一行：窗口已经画出来，可以放到最前面。
const SHOWN: &str = "@shown";
/// 两次测速之间至少隔这么久，太短时数字跳动。
const SPEED_WINDOW: Duration = Duration::from_millis(500);
/// 新测到的速度占多少，其余来自之前的速度。
const SPEED_WEIGHT: f64 = 0.4;

/// 首页打开文件传输窗口时用的参数。
#[derive(Args)]
pub struct TransferArgs {
    /// The other computer.
    peer: EndpointId,
    /// Its name, for the title.
    #[arg(long, default_value = "")]
    name: String,
    /// Device key file of the lobby that opens the window.
    #[arg(long)]
    key: Option<PathBuf>,
}

/// 窗口的两栏。
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub(super) enum Side {
    Here,
    There,
}

/// 打开一个位置得到的内容。
pub(super) enum Contents {
    /// "此电脑"：各个磁盘和常用文件夹
    Places(Vec<Place>),
    Folder(Listing),
}

/// 传输列表里的一行。
#[derive(Clone, Debug)]
pub(super) struct Record {
    pub id: u128,
    /// 传到哪一栏
    pub target: Side,
    /// 目标文件夹
    pub folder: String,
    /// 选中的第一项，打开所在位置时选中它
    pub first: String,
    pub count: usize,
    pub label: String,
    pub done: u64,
    pub total: u64,
    pub state: TransferState,
    /// 每秒字节数，还没有测到时为 0
    pub speed: f64,
    pub problem: Option<String>,
    sample: (Instant, u64),
}

impl Record {
    fn new(id: u128, target: Side, folder: &str, names: &[String]) -> Record {
        let first = names.first().cloned().unwrap_or_default();
        Record {
            id,
            target,
            folder: folder.to_owned(),
            label: first.clone(),
            first,
            count: names.len(),
            done: 0,
            total: 0,
            state: TransferState::Queued,
            speed: 0.0,
            problem: None,
            sample: (Instant::now(), 0),
        }
    }

    pub(super) fn is_over(&self) -> bool {
        matches!(self.state, TransferState::Complete | TransferState::Cancelled | TransferState::Failed)
    }

    /// 完成的比例，空文件和空文件夹在传完之前是 0。
    pub(super) fn fraction(&self) -> f32 {
        match self.state {
            TransferState::Complete => 1.0,
            _ if self.total == 0 => 0.0,
            _ => (self.done as f64 / self.total as f64).clamp(0.0, 1.0) as f32,
        }
    }

    pub(super) fn seconds_left(&self) -> Option<u64> {
        (self.speed >= 1.0).then(|| (self.total.saturating_sub(self.done) as f64 / self.speed).ceil() as u64)
    }

    fn follow(&mut self, job: TransferSnapshot, now: Instant) {
        self.label = job.label;
        self.done = job.bytes_done;
        self.total = job.bytes_total;
        if !matches!(job.state, TransferState::Running) {
            // 断线和排队的时间不算进速度
            self.speed = 0.0;
            self.sample = (now, self.done);
        } else {
            let spent = now.duration_since(self.sample.0);
            if spent >= SPEED_WINDOW {
                let measured = self.done.saturating_sub(self.sample.1) as f64 / spent.as_secs_f64();
                let is_first = self.speed == 0.0;
                self.speed = if is_first { measured } else { self.speed + SPEED_WEIGHT * (measured - self.speed) };
                self.sample = (now, self.done);
            }
        }
        self.state = job.state;
    }
}

fn follow(records: &mut [Record], event: FileUiEvent) {
    match event {
        FileUiEvent::Jobs { jobs, .. } => {
            let now = Instant::now();
            for job in jobs {
                if let Some(record) = records.iter_mut().find(|record| record.id == job.id && !record.is_over()) {
                    record.follow(job, now);
                }
            }
        }
        // 一次只进行一个传输，问题属于最前面没有结束的那个
        FileUiEvent::Error { message, .. } => {
            if let Some(record) = records.iter_mut().find(|record| !record.is_over()) {
                record.problem = Some(message);
            }
        }
        FileUiEvent::Text { .. } => {}
    }
}

type Records = Arc<Mutex<Vec<Record>>>;

fn lock(records: &Records) -> MutexGuard<'_, Vec<Record>> {
    records.lock().unwrap_or_else(PoisonError::into_inner)
}

/// 和一台电脑之间的浏览与传输。
pub(super) struct Transfers {
    runtime: tokio::runtime::Runtime,
    browser: Browser,
    records: Records,
    context: Arc<OnceLock<egui::Context>>,
}

impl Transfers {
    pub(super) fn new<F>(peer: EndpointId, dial: impl Fn(EndpointId) -> F + Send + Sync + 'static) -> Result<Transfers>
    where
        F: Future<Output = Result<FileLink>> + Send + 'static,
    {
        let runtime = tokio::runtime::Builder::new_multi_thread().enable_all().build()?;
        let records = Records::default();
        let context: Arc<OnceLock<egui::Context>> = Arc::default();
        let (changed, repaint) = (records.clone(), context.clone());
        let on_event = move |event| {
            follow(&mut lock(&changed), event);
            if let Some(context) = repaint.get() {
                context.request_repaint();
            }
        };
        let browser = Browser::new(peer, on_event, dial);
        Ok(Transfers { runtime, browser, records, context })
    }

    /// 有变化时重画这个窗口。
    pub(super) fn repaint_with(&self, context: &egui::Context) {
        // 只有一个窗口，重复设置时保留原来的
        let _ = self.context.set(context.clone());
    }

    /// 读取一个文件夹，空路径表示 "此电脑"。
    pub(super) fn open(&self, side: Side, path: &str) -> Receiver<Result<Contents, String>> {
        let (sender, answer) = channel();
        let (path, browser, context) = (path.to_owned(), self.browser.clone(), self.context.clone());
        self.runtime.spawn(async move {
            let result = match side {
                Side::There if path.is_empty() => browser.places().await.map(Contents::Places),
                Side::There => browser.list(&path).await.map(Contents::Folder),
                Side::Here => {
                    let read = move || match path.as_str() {
                        "" => places_here().map(Contents::Places),
                        path => list_here(path).map(Contents::Folder),
                    };
                    tokio::task::spawn_blocking(read).await.unwrap_or_else(|e| Err(e.to_string()))
                }
            };
            // 用户已经打开了别的文件夹时没有人等结果
            let _ = sender.send(result);
            if let Some(context) = context.get() {
                context.request_repaint();
            }
        });
        answer
    }

    /// 把本机的文件和文件夹发送到对方的 `folder`。
    pub(super) fn send(&self, sources: Vec<PathBuf>, folder: &str) {
        let name = |path: &PathBuf| path.file_name().map(|name| name.to_string_lossy().into_owned());
        let names: Vec<String> = sources.iter().filter_map(name).collect();
        self.begin(Side::There, folder, &names, |id| self.browser.send(id, sources, folder.to_owned()));
    }

    /// 把对方 `from` 里的 `items` 下载到本机的 `folder`。
    pub(super) fn fetch(&self, from: &str, items: Vec<Entry>, folder: &str) {
        let names: Vec<String> = items.iter().map(|item| item.name.clone()).collect();
        self.begin(Side::Here, folder, &names, |id| {
            self.browser.fetch(id, from.to_owned(), items, PathBuf::from(folder))
        });
    }

    fn begin(&self, target: Side, folder: &str, names: &[String], start: impl FnOnce(u128) -> Result<()>) {
        let id = match crate::files::nonce() {
            Ok(id) => id,
            Err(e) => return log!("file window: {e:#}"),
        };
        lock(&self.records).push(Record::new(id, target, folder, names));
        let _runtime = self.runtime.enter();
        if let Err(e) = start(id)
            && let Some(record) = lock(&self.records).iter_mut().find(|record| record.id == id)
        {
            record.state = TransferState::Failed;
            record.problem = Some(format!("{e:#}"));
        }
    }

    pub(super) fn cancel(&self, id: u128) {
        self.browser.cancel(id);
    }

    pub(super) fn records(&self) -> Vec<Record> {
        lock(&self.records).clone()
    }

    pub(super) fn clear_finished(&self) {
        lock(&self.records).retain(|record| !record.is_over());
    }

    /// 还没有结束的传输数量。
    pub(super) fn unfinished(&self) -> usize {
        lock(&self.records).iter().filter(|record| !record.is_over()).count()
    }
}

/// 本机时区的日期和时间，精确到分钟。
pub(super) fn date_text(modified_ms: i64) -> String {
    let (year, month, day, hour, minute) = local_date(modified_ms.div_euclid(1000));
    format!("{year:04}-{month:02}-{day:02} {hour:02}:{minute:02}")
}

#[cfg(not(windows))]
fn local_date(seconds: i64) -> (i32, i32, i32, i32, i32) {
    let time: libc::time_t = seconds;
    // SAFETY: 两个指针都指向本函数里的变量，全零是合法的 tm。
    let date = unsafe {
        let mut date: libc::tm = std::mem::zeroed();
        libc::localtime_r(&time, &mut date);
        date
    };
    (date.tm_year + 1900, date.tm_mon + 1, date.tm_mday, date.tm_hour, date.tm_min)
}

#[cfg(windows)]
fn local_date(seconds: i64) -> (i32, i32, i32, i32, i32) {
    use windows::Win32::{
        Foundation::{FILETIME, SYSTEMTIME},
        System::Time::{FileTimeToSystemTime, SystemTimeToTzSpecificLocalTime},
    };
    /// 从 1601 年到 1970 年的秒数。
    const EPOCH_GAP: i64 = 11_644_473_600;
    let ticks = seconds.saturating_add(EPOCH_GAP).max(0).saturating_mul(10_000_000) as u64;
    let file_time = FILETIME { dwLowDateTime: ticks as u32, dwHighDateTime: (ticks >> 32) as u32 };
    let (mut utc, mut local) = (SYSTEMTIME::default(), SYSTEMTIME::default());
    // SAFETY: 指针都指向本函数里的变量，失败时保留零值。
    let result = unsafe {
        FileTimeToSystemTime(&file_time, &mut utc)
            .and_then(|()| SystemTimeToTzSpecificLocalTime(None, &utc, &mut local))
    };
    let date = if result.is_ok() { local } else { utc };
    (date.wYear.into(), date.wMonth.into(), date.wDay.into(), date.wHour.into(), date.wMinute.into())
}

/// 在访达或资源管理器里显示下载好的文件。
pub(super) fn reveal(record: &Record) {
    let name = if record.count == 1 { &record.label } else { &record.first };
    if let Err(e) = super::diagnostics::reveal(&Path::new(&record.folder).join(name)) {
        log!("file window: {e:#}");
    }
}

/// 用临时密钥连接对方，`ask` 向本机节点要对方的地址和这台设备的签名。
pub(super) async fn dial(peer: EndpointId, ask: impl Fn(&str) -> Result<String> + Send + 'static) -> Result<FileLink> {
    let secret = SecretKey::generate();
    let session = secret.public();
    let (plan, proof) = tokio::task::spawn_blocking(move || {
        let plan = ask(&format!("dial\t{peer}"))?;
        let proof = ask(&format!("proof\t{session}"))?;
        ensure!(!proof.is_empty(), "missing service device proof");
        Ok((plan, proof))
    })
    .await??;
    let mut fields = plan.split('\t');
    let mut list = || fields.next().unwrap_or("").split(',').map(str::to_owned).collect::<Vec<_>>();
    let addrs: Vec<_> = list().iter().filter_map(|text| text.parse().ok()).collect();
    let mut via: Vec<_> = list().iter().filter_map(|text| text.parse().ok()).collect();
    let own: Vec<_> = list().iter().filter_map(|text| text.parse().ok()).collect();
    let public = fields.next() == Some("1");
    if via.is_empty() {
        via = own.clone();
        if public && via.is_empty() {
            via.extend(net::public_relays());
        }
    }
    let relays = net::Relays { own, public, theirs: via.clone(), token: Some(proof.clone()), keep: false };
    let endpoint = net::endpoint(secret, &relays, true).await?;
    let wait = Duration::from_secs(15);
    let dialled = net::connect_with_fallback(&endpoint, peer, &addrs, &via, &[], FILES_ALPN, wait, || None).await;
    match dialled.result {
        net::DialResult::Connected(conn) => Ok(FileLink::delegated(conn, endpoint, proof)),
        net::DialResult::Failed(e) => Err(e.into()),
        _ => anyhow::bail!("could not reach the file peer"),
    }
}

/// 首页要求显示时放到最前面，首页退出后这个窗口也结束。
fn follow_lobby() -> Result<()> {
    let reader = std::thread::Builder::new().name("lobby lines".into()).spawn(|| {
        for line in std::io::stdin().lines() {
            match line {
                Ok(line) if line == SHOW => super::tray::show(),
                Ok(_) => {}
                Err(_) => break,
            }
        }
        std::process::exit(0);
    });
    reader.map(drop).context("lobby lines")
}

/// 告诉首页窗口已经画出来。
pub(super) fn tell_shown() {
    // 从终端启动时没有首页在读，写不出去也不影响使用
    let _ = writeln!(std::io::stdout(), "{SHOWN}");
}

/// 首页打开着的一个传输窗口。
struct OpenWindow {
    process: u32,
    input: ChildStdin,
}

/// 首页打开着的传输窗口，每台对方电脑最多一个。
#[derive(Default)]
pub(super) struct TransferWindows(Arc<Mutex<HashMap<EndpointId, OpenWindow>>>);

impl TransferWindows {
    /// 打开和 `peer` 的窗口，已经打开时放到最前面。`on_crash` 收到日志文件的位置。
    pub(super) fn open(
        &self,
        peer: EndpointId,
        name: &str,
        key: &Path,
        on_crash: impl FnOnce(&Path) + Send + 'static,
    ) -> Result<()> {
        let mut windows = self.0.lock().unwrap_or_else(PoisonError::into_inner);
        if let Some(window) = windows.get_mut(&peer) {
            allow_front(window.process);
            if writeln!(window.input, "{SHOW}").is_ok() {
                return Ok(());
            }
        }
        let log_path = key.with_file_name(format!("files-{}.log", peer.fmt_short()));
        let mut child = start(peer, name, key, &log_path)?;
        let process = child.id();
        allow_front(process);
        let input = child.stdin.take().context("window input")?;
        windows.insert(peer, OpenWindow { process, input });
        let open = self.0.clone();
        let waiting = move || {
            let status = wait(&mut child);
            let mut windows = open.lock().unwrap_or_else(PoisonError::into_inner);
            if windows.get(&peer).is_some_and(|window| window.process == process) {
                windows.remove(&peer);
            }
            drop(windows);
            if !status.is_ok_and(|status| status.success()) {
                on_crash(&log_path);
            }
        };
        std::thread::Builder::new().name("file window".into()).spawn(waiting)?;
        Ok(())
    }
}

fn start(peer: EndpointId, name: &str, key: &Path, log_path: &Path) -> Result<Child> {
    let mut command = Command::new(crate::install::live_exe()?);
    command.arg("files").arg(peer.to_string()).arg("--name").arg(name).arg("--key").arg(key);
    command.stdin(Stdio::piped()).stdout(Stdio::piped());
    match super::backend::open_session_log(log_path) {
        Ok(file) => command.stderr(file),
        Err(e) => {
            log!("lobby: could not open {}: {e}", log_path.display());
            command.stderr(Stdio::null())
        }
    };
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        command.creation_flags(windows::Win32::System::Threading::CREATE_NO_WINDOW.0);
    }
    command.spawn().context("start the file transfer window")
}

/// 等窗口退出，窗口画出来时把它放到最前面。
fn wait(child: &mut Child) -> std::io::Result<ExitStatus> {
    if let Some(output) = child.stdout.take() {
        for line in BufReader::new(output).lines().map_while(Result::ok) {
            if line == SHOWN {
                allow_front(child.id());
            }
        }
    }
    child.wait()
}

/// 让这个进程的窗口能到最前面，系统只允许在最前面的程序让出位置。
fn allow_front(process: u32) {
    #[cfg(target_os = "macos")]
    super::host::hand_front_to(process);
    #[cfg(windows)]
    // SAFETY: 只传进程编号。失败时窗口仍然打开，只是不在最前面。
    unsafe {
        let _ = windows::Win32::UI::WindowsAndMessaging::AllowSetForegroundWindow(process);
    }
}

pub fn run(args: TransferArgs) -> Result<()> {
    let key = args.key.unwrap_or_else(net::default_key_path);
    crate::i18n::init_from_key(&key);
    crate::theme::init_from_key(&key);
    follow_lobby()?;
    let ask = |line: &str| super::backend::parse_node_reply(&crate::node::call_here(line)?);
    let transfers = Transfers::new(args.peer, move |peer| dial(peer, ask))?;
    super::ui::run_transfer(transfers, args.name)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn job(id: u128, bytes_done: u64, state: TransferState) -> TransferSnapshot {
        TransferSnapshot { id, label: "a.txt".into(), bytes_done, bytes_total: 1000, state }
    }

    #[test]
    fn a_problem_belongs_to_the_transfer_under_way() {
        let peer = SecretKey::generate().public();
        let names = ["a.txt".to_owned()];
        let mut records: Vec<Record> = (1..=3).map(|id| Record::new(id, Side::There, "/tmp", &names)).collect();
        let jobs = vec![job(1, 1000, TransferState::Complete), job(2, 10, TransferState::Running)];
        follow(&mut records, FileUiEvent::Jobs { peer, jobs });
        follow(&mut records, FileUiEvent::Error { peer, message: "no space".into() });
        follow(&mut records, FileUiEvent::Jobs { peer, jobs: vec![job(2, 10, TransferState::Failed)] });
        assert_eq!(records.iter().filter(|record| record.is_over()).count(), 2);
        let problems: Vec<_> = records.iter().map(|record| record.problem.as_deref()).collect();
        assert_eq!(problems, [None, Some("no space"), None]);
        assert_eq!(records[0].fraction(), 1.0);
    }

    /// 和一台真实的电脑互传文件，用 `--ignored` 运行。先用同一个 HOME 和 TMPDIR 运行 `desklink host`，
    /// 双方都免确认，RC_TEST_FILES_PEER 写对方的设备号，RC_TEST_FILES_FOLDER 写另外要列出的文件夹。
    #[test]
    #[ignore]
    fn files_go_both_ways_with_a_real_computer() -> Result<()> {
        use rc_proto::files::PlaceKind;
        const LIMIT: Duration = Duration::from_secs(30);
        let peer: EndpointId = std::env::var("RC_TEST_FILES_PEER")?.parse()?;
        let ask = |line: &str| crate::lobby::backend::parse_node_reply(&crate::node::call_here(line)?);
        let transfers = Transfers::new(peer, move |peer| dial(peer, ask))?;
        let there = |path: &str| {
            transfers.open(Side::There, path).recv_timeout(LIMIT)?.map_err(|e| anyhow::anyhow!("{path}: {e}"))
        };
        let names = |path: &str| -> Result<Vec<String>> {
            let Contents::Folder(listing) = there(path)? else { anyhow::bail!("{path} is not a folder") };
            Ok(listing.items.into_iter().map(|item| item.name).collect())
        };
        let finish = || -> Result<()> {
            let start = Instant::now();
            while transfers.unfinished() > 0 {
                ensure!(start.elapsed() < LIMIT, "{:?}", transfers.records());
                std::thread::sleep(Duration::from_millis(50));
            }
            let records = transfers.records();
            let is_done = |record: &Record| matches!(record.state, TransferState::Complete);
            ensure!(records.iter().all(is_done), "{records:?}");
            println!("传输用时 {:.1} 秒", start.elapsed().as_secs_f32());
            transfers.clear_finished();
            Ok(())
        };

        let Contents::Places(places) = there("")? else { anyhow::bail!("no places") };
        for place in &places {
            println!("{:?} {} {:?}：{} 项", place.kind, place.path, place.label, names(&place.path)?.len());
        }
        let downloads = places.iter().find(|place| place.kind == PlaceKind::Downloads).context("no downloads")?;

        // macOS 的 /tmp 是链接，传输时不接受
        let work = make_work_dir()?.canonicalize()?;
        let folder = work.join("文件传输检查");
        std::fs::create_dir_all(folder.join("里层/空文件夹"))?;
        let big: Vec<u8> = (0..20_000_000_u32).map(|n| (n.wrapping_mul(2_654_435_761) >> 24) as u8).collect();
        std::fs::write(folder.join("里层/big.bin"), &big)?;
        std::fs::write(folder.join("报告 (1).txt"), "内容")?;
        transfers.send(vec![folder.clone()], &downloads.path);
        finish()?;
        transfers.send(vec![folder.join("报告 (1).txt")], &downloads.path);
        transfers.send(vec![folder.join("报告 (1).txt")], &downloads.path);
        finish()?;
        if let Ok(extra) = std::env::var("RC_TEST_FILES_FOLDER") {
            let (parent, name) = extra.rsplit_once(['\\', '/']).context("no parent")?;
            ensure!(names(parent)?.iter().any(|item| item == name), "{extra} is not listed");
            transfers.send(vec![folder.clone()], &extra);
            finish()?;
            println!("{extra}：{:?}", names(&extra)?);
        }

        let Contents::Folder(listing) = there(&downloads.path)? else { anyhow::bail!("not a folder") };
        println!("对方的下载：{:?}", listing.items.iter().map(|item| &item.name).collect::<Vec<_>>());

        let back = work.join("back");
        std::fs::create_dir(&back)?;
        let items = listing.items.into_iter().filter(|item| item.name == "文件传输检查").collect();
        transfers.fetch(&downloads.path, items, back.to_str().context("path")?);
        finish()?;
        ensure!(std::fs::read(back.join("文件传输检查/里层/big.bin"))? == big);
        ensure!(std::fs::read_to_string(back.join("文件传输检查/报告 (1).txt"))? == "内容");
        ensure!(back.join("文件传输检查/里层/空文件夹").is_dir());
        std::fs::remove_dir_all(&work)?;
        Ok(())
    }

    fn make_work_dir() -> Result<PathBuf> {
        let dir = std::env::temp_dir().join(format!("desklink-files-{:032x}", crate::files::nonce()?));
        std::fs::create_dir(&dir)?;
        Ok(dir)
    }

    #[test]
    fn speed_leaves_out_the_time_without_a_connection() {
        let names = ["a.txt".to_owned()];
        let mut record = Record::new(1, Side::Here, "/tmp", &names);
        let start = record.sample.0;
        let after = |seconds: u64| start + Duration::from_secs(seconds);
        record.follow(job(1, 100, TransferState::Running), after(1));
        assert_eq!((record.speed, record.seconds_left()), (100.0, Some(9)));
        record.follow(job(1, 100, TransferState::Interrupted), after(60));
        assert_eq!(record.seconds_left(), None);
        record.follow(job(1, 300, TransferState::Running), after(61));
        assert_eq!(record.speed, 200.0);
    }
}
