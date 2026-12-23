/*!
 * 粘贴对方复制的文件：先等一小会，没下载完就转到后台，完成后再按一次 ⌘V 粘贴
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    path::{Path, PathBuf},
    sync::{
        Arc, Condvar, Mutex, MutexGuard, PoisonError,
        atomic::{AtomicBool, AtomicIsize, AtomicU64, Ordering},
    },
    time::{Duration, Instant},
};

use anyhow::{Context, Result, bail, ensure};

use super::paste_panel;
use crate::{clipfiles::Entry, files, i18n::tr, log, net, store};

/// 粘贴时访达和会话窗口都在等，超过这个时间就让它们继续响应。
const WAIT: Duration = Duration::from_millis(1500);
const PROGRESS_INTERVAL: Duration = Duration::from_millis(200);

/// 取一个文件存到指定位置，每收到一段就报告字节数，报告返回错误时停止。
pub(super) type Get = dyn Fn(u32, &Entry, &Path, &dyn Fn(u64) -> Result<()>) -> Result<()> + Send + Sync;

/// 转到后台的下载结束，或者下载失败时调用一次。
pub(super) type Finished = dyn Fn(&Arc<Fetch>, Result<Vec<PathBuf>>) + Send + Sync;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Stage {
    Waiting,
    Running,
    Done,
    Failed,
}

struct State {
    stage: Stage,
    /// 第一次粘贴的时间
    asked: Option<Instant>,
    /// 粘贴时没有等到，之后都不再直接给出文件，避免只粘贴了一部分
    is_late: bool,
}

/// 对方的一次复制，粘贴时才开始下载。
pub(super) struct Fetch {
    entries: Arc<Vec<Entry>>,
    folder: PathBuf,
    get: Box<Get>,
    finished: Box<Finished>,
    state: Mutex<State>,
    changed: Condvar,
    is_cancelled: AtomicBool,
    received: AtomicU64,
    /// 放到剪贴板时的 changeCount，不一样说明用户又复制了别的内容
    offered: AtomicIsize,
    /// 用户在会话窗口里操作时有程序读了剪贴板，要重新放一次才能粘贴
    is_refused: AtomicBool,
}

impl Fetch {
    pub(super) fn new(entries: Arc<Vec<Entry>>, folder: PathBuf, get: Box<Get>, finished: Box<Finished>) -> Arc<Fetch> {
        Arc::new(Fetch {
            entries,
            folder,
            get,
            finished,
            state: Mutex::new(State { stage: Stage::Waiting, asked: None, is_late: false }),
            changed: Condvar::new(),
            is_cancelled: AtomicBool::new(false),
            received: AtomicU64::new(0),
            offered: AtomicIsize::new(-1),
            is_refused: AtomicBool::new(false),
        })
    }

    pub(super) fn set_offered(&self, count: isize) {
        self.offered.store(count, Ordering::Release);
    }

    pub(super) fn is_offered(&self, count: isize) -> bool {
        self.offered.load(Ordering::Acquire) == count
    }

    pub(super) fn folder(&self) -> &Path {
        &self.folder
    }

    pub(super) fn is_running(&self) -> bool {
        self.lock().stage == Stage::Running
    }

    pub(super) fn refuse(&self) {
        self.is_refused.store(true, Ordering::Release);
    }

    pub(super) fn is_refused(&self) -> bool {
        self.is_refused.load(Ordering::Acquire)
    }

    /// 粘贴第 `index` 项：等到全部下载完就返回它的位置，等不到返回 None。
    pub(super) fn paste(self: &Arc<Self>, index: usize) -> Option<PathBuf> {
        let entry = self.entries.get(index)?;
        let mut state = self.lock();
        if state.stage == Stage::Waiting {
            state.stage = Stage::Running;
            let fetch = self.clone();
            let worker = std::thread::Builder::new().name("paste".into()).spawn(move || fetch.run());
            if let Err(e) = worker {
                log!("clipboard: paste thread: {e}");
                state.stage = Stage::Failed;
            }
        }
        let deadline = *state.asked.get_or_insert_with(Instant::now) + WAIT;
        while state.stage == Stage::Running && !state.is_late {
            let left = deadline.saturating_duration_since(Instant::now());
            if left.is_zero() {
                state.is_late = true;
                log!("clipboard: pasting goes on in the background");
                self.show_progress();
                break;
            }
            state = self.changed.wait_timeout(state, left).unwrap_or_else(PoisonError::into_inner).0;
        }
        (state.stage == Stage::Done && !state.is_late).then(|| self.folder.join(&entry.rel))
    }

    fn lock(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn run(self: Arc<Self>) {
        let started = Instant::now();
        let result = self.download();
        let is_late = {
            let mut state = self.lock();
            state.stage = if result.is_ok() { Stage::Done } else { Stage::Failed };
            self.changed.notify_all();
            state.is_late
        };
        let megabytes = self.received.load(Ordering::Relaxed) as f64 / 1e6;
        match &result {
            Ok(_) => log!("clipboard: pasted files ({megabytes:.1} MB in {} ms)", started.elapsed().as_millis()),
            Err(e) => log!("clipboard: could not paste the other side's files: {e:#}"),
        }
        if result.is_err() {
            let _ = std::fs::remove_dir_all(&self.folder);
        }
        // 取消时用户已经知道结果，面板也已经关了
        if (is_late || result.is_err()) && !self.is_cancelled.load(Ordering::Acquire) {
            (self.finished)(&self, result);
        }
    }

    /// 下载全部文件，返回最外层的文件和文件夹。
    fn download(self: &Arc<Self>) -> Result<Vec<PathBuf>> {
        let shown = Mutex::new(Instant::now());
        let count = |bytes: u64| {
            ensure!(!self.is_cancelled.load(Ordering::Acquire), "cancelled");
            self.received.fetch_add(bytes, Ordering::Relaxed);
            let mut shown = shown.lock().unwrap_or_else(PoisonError::into_inner);
            if shown.elapsed() >= PROGRESS_INTERVAL {
                *shown = Instant::now();
                if self.lock().is_late {
                    self.show_progress();
                }
            }
            Ok(())
        };
        let mut roots = Vec::new();
        for (index, entry) in self.entries.iter().enumerate() {
            count(0)?;
            let path = self.folder.join(&entry.rel);
            if entry.dir {
                std::fs::create_dir_all(&path)?;
            } else {
                if let Some(parent) = path.parent() {
                    std::fs::create_dir_all(parent)?;
                }
                (self.get)(index as u32, entry, &path, &count).with_context(|| entry.rel.clone())?;
            }
            if !entry.rel.contains('/') {
                roots.push(path);
            }
        }
        Ok(roots)
    }

    fn show_progress(self: &Arc<Self>) {
        let total: u64 = self.entries.iter().map(|entry| entry.size).sum();
        let received = self.received.load(Ordering::Relaxed);
        let fetch = self.clone();
        paste_panel::show_progress(paste_panel::Progress {
            title: format!("{} {}", tr("正在下载", "Downloading"), self.describe()),
            detail: format!(
                "{} / {}  {}",
                size_text(received),
                size_text(total),
                tr("下载完再按一次 ⌘V", "Press ⌘V again when done")
            ),
            share: if total == 0 { 0.0 } else { received as f64 / total as f64 },
            cancel: Box::new(move || fetch.is_cancelled.store(true, Ordering::Release)),
        });
    }

    /// 要粘贴的内容：只有一项时写名字，多项时写数量。
    pub(super) fn describe(&self) -> String {
        let mut roots = self.entries.iter().filter(|entry| !entry.rel.contains('/'));
        match (roots.next(), roots.count()) {
            (Some(only), 0) => only.rel.clone(),
            (_, others) if crate::i18n::is_en() => format!("{} items", others + 1),
            (_, others) => format!("{} 项", others + 1),
        }
    }
}

fn size_text(bytes: u64) -> String {
    match bytes as f64 {
        size if size >= 1e9 => format!("{:.2} GB", size / 1e9),
        size if size >= 1e6 => format!("{:.1} MB", size / 1e6),
        size => format!("{:.0} KB", size / 1e3),
    }
}

/// 后台下载完，文件已经放到剪贴板。
pub(super) fn tell_ready(fetch: &Fetch) {
    let title = format!("{} {}", tr("已下载", "Downloaded"), fetch.describe());
    paste_panel::show_result(title, tr("现在按 ⌘V 就能粘贴", "Press ⌘V to paste now").to_owned());
}

pub(super) fn tell_failure(fetch: &Fetch, advice: &str) {
    let title = format!("{} {}", tr("没有下载完", "Could not download"), fetch.describe());
    paste_panel::show_result(title, advice.to_owned());
}

/// 剪贴板已经换成别的内容或会话已经关闭，把下载好的文件存到接收目录。
pub(super) fn keep(fetch: &Fetch, paths: &[PathBuf]) {
    match save_received(paths) {
        Ok(folder) => {
            let title = format!("{} {}", tr("已下载", "Downloaded"), fetch.describe());
            let detail = format!("{} {}", tr("已存到", "Saved in"), folder.display());
            paste_panel::show_result(title, detail);
        }
        Err(e) => {
            log!("clipboard: could not keep the pasted files: {e:#}");
            tell_failure(fetch, tr("无法写入接收目录", "Could not write to the folder for received files"));
        }
    }
}

fn save_received(paths: &[PathBuf]) -> Result<PathBuf> {
    let home = std::env::home_dir().context("no home folder")?;
    let settings = store::Settings::load(&store::settings_path(&net::default_key_path()));
    let folder = files::platform::default_dir(&home, settings.file_save_dir.as_deref(), true)?;
    for path in paths {
        let name = path.file_name().context("no file name")?;
        std::fs::rename(path, free_path(&folder, Path::new(name))?)?;
    }
    Ok(folder)
}

/// 目录里还没有使用的文件名，重名时在扩展名前加编号。
fn free_path(folder: &Path, name: &Path) -> Result<PathBuf> {
    let stem = name.file_stem().context("no file name")?.to_string_lossy().into_owned();
    let extension = name.extension().map(|text| format!(".{}", text.to_string_lossy())).unwrap_or_default();
    let first = folder.join(name);
    if !first.exists() {
        return Ok(first);
    }
    for number in 2..1000 {
        let path = folder.join(format!("{stem} {number}{extension}"));
        if !path.exists() {
            return Ok(path);
        }
    }
    bail!("too many files named {stem}");
}

/// 删掉以前粘贴留下的文件夹，正在下载的和别的会话正在用的留着。
pub(super) fn clean_folders(root: &Path, in_use: &[PathBuf]) {
    let Ok(folders) = std::fs::read_dir(root) else { return };
    for folder in folders.flatten() {
        let name = folder.file_name().to_string_lossy().into_owned();
        let owner = name.split('-').next().and_then(|text| text.parse::<i32>().ok());
        let is_ours = owner == Some(std::process::id() as i32);
        // SAFETY: 信号 0 只检查进程是否存在，不会影响它
        let is_running = owner.is_some_and(|pid| pid > 0 && unsafe { libc::kill(pid, 0) } == 0);
        if (is_ours || !is_running) && !in_use.contains(&folder.path()) {
            let _ = std::fs::remove_dir_all(folder.path());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::mpsc::{Receiver, channel};

    fn entries() -> Arc<Vec<Entry>> {
        let entry = |rel: &str, dir: bool, size: u64| Entry { rel: rel.into(), dir, size, mtime: 0 };
        Arc::new(vec![entry("folder", true, 0), entry("folder/a.txt", false, 5), entry("b.txt", false, 5)])
    }

    fn folder(name: &str) -> PathBuf {
        let path = std::env::temp_dir().join(format!("desklink-paste-test-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&path);
        std::fs::create_dir_all(&path).unwrap();
        path
    }

    /// 每个文件用 `delay` 的时间下载。
    fn fetch(name: &str, delay: Duration) -> (Arc<Fetch>, Receiver<Result<Vec<PathBuf>>>) {
        let (results, finished) = channel();
        let get = move |_: u32, _: &Entry, path: &Path, count: &dyn Fn(u64) -> Result<()>| {
            std::thread::sleep(delay);
            std::fs::write(path, "hello")?;
            count(5)
        };
        let fetch = Fetch::new(
            entries(),
            folder(name),
            Box::new(get),
            Box::new(move |_, result| results.send(result).unwrap()),
        );
        (fetch, finished)
    }

    #[test]
    fn small_files_are_there_at_the_first_paste() {
        let (fetch, finished) = fetch("small", Duration::ZERO);
        let path = fetch.paste(0).unwrap();
        assert_eq!(std::fs::read_to_string(path.join("a.txt")).unwrap(), "hello");
        assert_eq!(std::fs::read_to_string(fetch.paste(2).unwrap()).unwrap(), "hello");
        assert!(finished.recv_timeout(Duration::from_millis(200)).is_err());
        std::fs::remove_dir_all(&fetch.folder).unwrap();
    }

    #[test]
    fn large_files_go_on_in_the_background_and_come_all_at_once() {
        let (fetch, finished) = fetch("large", Duration::from_millis(1100));
        let started = Instant::now();
        assert_eq!(fetch.paste(0), None);
        assert!(started.elapsed() < WAIT + Duration::from_millis(500));
        // 剩下的项不再等，也不会在下载完后单独给出
        let again = Instant::now();
        assert_eq!(fetch.paste(2), None);
        assert!(again.elapsed() < Duration::from_millis(200));
        let paths = finished.recv_timeout(Duration::from_secs(5)).unwrap().unwrap();
        assert_eq!(paths, [fetch.folder.join("folder"), fetch.folder.join("b.txt")]);
        assert_eq!(fetch.paste(2), None);
        std::fs::remove_dir_all(&fetch.folder).unwrap();
    }

    #[test]
    fn a_cancelled_download_leaves_nothing() {
        let (fetch, finished) = fetch("cancelled", Duration::from_millis(1100));
        assert_eq!(fetch.paste(0), None);
        fetch.is_cancelled.store(true, Ordering::Release);
        assert!(finished.recv_timeout(Duration::from_secs(2)).is_err());
        assert!(!fetch.folder.exists());
    }

    #[test]
    fn a_taken_name_gets_a_number() {
        let folder = folder("names");
        assert_eq!(free_path(&folder, Path::new("a.txt")).unwrap(), folder.join("a.txt"));
        std::fs::write(folder.join("a.txt"), "").unwrap();
        std::fs::write(folder.join("a 2.txt"), "").unwrap();
        assert_eq!(free_path(&folder, Path::new("a.txt")).unwrap(), folder.join("a 3.txt"));
        std::fs::remove_dir_all(&folder).unwrap();
    }

    #[test]
    fn only_folders_nobody_uses_are_removed() {
        let root = folder("clean");
        let own = format!("{}-1", std::process::id());
        let busy = format!("{}-2", std::process::id());
        for name in [own.as_str(), busy.as_str(), "1-1", "999999999-1"] {
            std::fs::create_dir(root.join(name)).unwrap();
        }
        clean_folders(&root, &[root.join(&busy)]);
        assert!(root.join(&busy).exists() && !root.join(&own).exists() && !root.join("999999999-1").exists());
        std::fs::remove_dir_all(&root).unwrap();
    }
}
