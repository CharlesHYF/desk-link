use super::*;
use api::{FileCommand, FileUiEvent, TransferSnapshot, TransferState};
use std::{collections::{HashMap, VecDeque}, pin::Pin, task::{Poll, Waker}, time::Instant};
use tokio::sync::{Notify, mpsc::UnboundedReceiver};

#[derive(Clone)]
pub(crate) struct FileLink {
    conn: Connection,
    _endpoint: Option<iroh::Endpoint>,
    proof: String,
}

impl FileLink {
    pub(crate) fn direct(conn: Connection) -> Self {
        Self { conn, _endpoint: None, proof: String::new() }
    }

    pub(crate) fn delegated(conn: Connection, endpoint: iroh::Endpoint, proof: String) -> Self {
        Self { conn, _endpoint: Some(endpoint), proof }
    }
}

impl std::ops::Deref for FileLink {
    type Target = Connection;

    fn deref(&self) -> &Connection { &self.conn }
}

/// What the other side is told a connection is for.
#[derive(Clone, Copy, PartialEq)]
enum Use { Send, Text, Browse }

enum Task {
    /// `into`: a folder there, else the one it saves received files to.
    Upload { sources: Vec<PathBuf>, into: Option<String> },
    Text(String),
    /// `items` of the other computer's `folder`.
    Download { folder: String, items: Vec<Entry>, dest: PathBuf },
}

impl Task {
    fn link(&self) -> Use {
        match self {
            Self::Text(_) => Use::Text,
            Self::Upload { into: None, .. } => Use::Send,
            Self::Upload { .. } | Self::Download { .. } => Use::Browse,
        }
    }

    fn label(&self) -> Result<String> {
        let (first, count) = match self {
            Self::Text(_) => return Ok(crate::i18n::tr("文字", "Text").into()),
            Self::Upload { sources, .. } =>
                (sources.first().and_then(|p| p.file_name()?.to_str()).context("no selection")?, sources.len()),
            Self::Download { items, .. } => (items.first().context("no selection")?.name.as_str(), items.len()),
        };
        Ok(if count > 1 { format!("{first} +{}", count - 1) } else { first.to_owned() })
    }
}

/// How long a cut transfer keeps trying to reach the other computer again.
const RECONNECT_WAIT: Duration = Duration::from_secs(90);

type Dial = dyn Fn(EndpointId) -> Pin<Box<dyn Future<Output = Result<FileLink>> + Send>> + Send + Sync;

struct Client {
    peer: EndpointId,
    dial: Arc<Dial>,
    emit: Arc<dyn Fn(FileUiEvent) + Send + Sync>,
    jobs: Mutex<Vec<(TransferSnapshot, Arc<Notify>)>>,
    pending: Mutex<Vec<TransferSnapshot>>,
    /// The one connection all browsing shares.
    browsing: tokio::sync::Mutex<Option<FileLink>>,
    /// Transfers of a browsing window go one after another.
    turn: Arc<tokio::sync::Semaphore>,
}

#[cfg(win_mac_desktop)]
pub(crate) fn service_policy(cmd: &FileCommand) -> Result<Option<Vec<TransferSnapshot>>> {
    let reply = crate::node::call_here(&format!("file-action\t{}", serde_json::to_string(cmd)?))?;
    if let Some(e) = reply.strip_prefix("err\t") { bail!("{e}"); }
    Ok(serde_json::from_str(reply.strip_prefix("ok\t").context("invalid file policy response")?)?)
}

pub(crate) async fn run<F>(
    mut rx: UnboundedReceiver<FileCommand>,
    on_event: impl Fn(FileUiEvent) + Send + Sync + 'static,
    dial: impl Fn(EndpointId) -> F + Send + Sync + 'static,
    policy: impl Fn(&FileCommand) -> Result<Option<Vec<TransferSnapshot>>> + Send + Sync + 'static,
) where F: Future<Output = Result<FileLink>> + Send + 'static {
    let dial: Arc<Dial> = Arc::new(move |id| Box::pin(dial(id)));
    let emit = Arc::new(on_event);
    let policy = Arc::new(policy);
    let mut peers = HashMap::new();
    while let Some(cmd) = rx.recv().await {
        let peer = cmd.peer();
        let client = peers.entry(peer).or_insert_with(|| Client::new(peer, dial.clone(), emit.clone())).clone();
        if let FileCommand::Cancel { job, .. } = cmd
            && let Some((_, cancel)) = client.jobs.lock().unwrap().iter().find(|(item, _)| item.id == job) {
            cancel.notify_one();
            continue;
        }
        let check = policy.clone();
        let result = tokio::task::spawn_blocking(move || (check(&cmd), cmd)).await;
        match result {
            Ok((Ok(Some(items)), _)) => {
                let empty = items.is_empty();
                let old = std::mem::replace(&mut *client.pending.lock().unwrap(), items);
                if !empty || !old.is_empty() { client.notify(); }
            }
            Ok((Ok(None), cmd)) => {
                let task = match cmd {
                    FileCommand::Send { sources, .. } => Task::Upload { sources, into: None },
                    FileCommand::SendText { text, .. } => Task::Text(text),
                    FileCommand::Refresh { .. } | FileCommand::Cancel { .. } => unreachable!(),
                };
                if let Err(e) = nonce().and_then(|id| client.enqueue(id, task)) { client.error(e); }
            }
            Ok((Err(e), FileCommand::Refresh { .. })) => crate::log!("file refresh: {e:#}"),
            Ok((Err(e), _)) => client.error(e),
            Err(e) => client.error(e),
        }
    }
    for client in peers.into_values() {
        for (_, cancel) in client.jobs.lock().unwrap().iter() { cancel.notify_one(); }
    }
}

impl Client {
    fn new(peer: EndpointId, dial: Arc<Dial>, emit: Arc<dyn Fn(FileUiEvent) + Send + Sync>) -> Arc<Self> {
        Arc::new(Self {
            peer, dial, emit, jobs: Mutex::default(), pending: Mutex::default(),
            browsing: Default::default(), turn: Arc::new(tokio::sync::Semaphore::new(1)),
        })
    }

    fn error(&self, message: impl std::fmt::Display) {
        (self.emit)(FileUiEvent::Error { peer: self.peer, message: message.to_string() });
    }

    fn notify(&self) {
        let mut jobs = self.pending.lock().unwrap().clone();
        jobs.extend(self.jobs.lock().unwrap().iter().map(|(job, _)| job.clone()));
        (self.emit)(FileUiEvent::Jobs { peer: self.peer, jobs });
    }

    fn change(&self, id: u128, f: impl FnOnce(&mut TransferSnapshot)) {
        if let Some((item, _)) = self.jobs.lock().unwrap().iter_mut().find(|(item, _)| item.id == id) { f(item); }
        self.notify();
    }

    /// Lines up for `turn` before returning, so the order is that of the calls and not of the threads they start.
    fn line_up(&self) -> impl Future<Output = Result<tokio::sync::OwnedSemaphorePermit>> + Send + use<> {
        let mut place = Box::pin(tokio::task::unconstrained(self.turn.clone().acquire_owned()));
        let first = place.as_mut().poll(&mut std::task::Context::from_waker(Waker::noop()));
        async move {
            Ok(match first {
                Poll::Ready(turn) => turn?,
                Poll::Pending => place.await?,
            })
        }
    }

    fn enqueue(self: &Arc<Self>, id: u128, task: Task) -> Result<()> {
        let label = task.label()?;
        let cancel = Arc::new(Notify::new());
        self.jobs.lock().unwrap().push((TransferSnapshot {
            id, label, bytes_done: 0, bytes_total: 0, state: TransferState::Queued,
        }, cancel.clone()));
        self.notify();
        let turn = (task.link() == Use::Browse).then(|| self.line_up());
        let client = self.clone();
        let rt = tokio::runtime::Handle::current();
        tokio::task::spawn_blocking(move || rt.block_on(async {
            let (mut active, mut held) = (None, None);
            let work = async {
                if let Some(turn) = turn { held = Some(turn.await?); }
                client.perform(id, task, &mut active).await
            };
            let state = tokio::select! {
                result = work => match result {
                    Ok(()) => TransferState::Complete,
                    Err(e) => {
                        client.error(user_text(&e));
                        TransferState::Failed
                    }
                },
                _ = cancel.notified() => TransferState::Cancelled,
            };
            if let Some((conn, file_id)) = active && conn.close_reason().is_none() {
                let _ = timeout(Duration::from_secs(2), exchange(&conn, Request::Cancel { id: file_id })).await;
            }
            client.change(id, |job| job.state = state);
            client.jobs.lock().unwrap().retain(|(item, _)| item.id != id);
            // The next transfer starts once this one has been reported.
            drop(held);
        }));
        Ok(())
    }

    async fn connect(&self, link: Use) -> Result<FileLink> {
        if link != Use::Browse { return self.dial(link).await; }
        let mut shared = self.browsing.lock().await;
        if let Some(c) = shared.as_ref().filter(|c| c.close_reason().is_none()) { return Ok(c.clone()); }
        let c = self.dial(link).await?;
        *shared = Some(c.clone());
        Ok(c)
    }

    async fn dial(&self, link: Use) -> Result<FileLink> {
        let c = (self.dial)(self.peer).await?;
        ensure!(c.remote_id() == self.peer && c.alpn() == FILES_ALPN, "wrong file peer");
        let intent = match link { Use::Send => "", Use::Text => "text:", Use::Browse => BROWSE };
        crate::net::send_file_identity(&c, &format!("{intent}{}", c.proof)).await?;
        Ok(c)
    }

    /// After `e`: a new connection if the old one was cut, else why it ended.
    async fn reconnect(
        &self, id: u128, conn: &FileLink, e: anyhow::Error, since: &mut Option<Instant>, link: Use,
    ) -> Result<FileLink> {
        use iroh::endpoint::ConnectionError;
        let since = *match conn.close_reason() {
            Some(ConnectionError::TimedOut | ConnectionError::Reset) => since.get_or_insert_with(Instant::now),
            _ => return Err(closed_reason(conn, link).unwrap_or(e)),
        };
        if since.elapsed() >= RECONNECT_WAIT { return Err(e); }
        self.change(id, |job| job.state = TransferState::Interrupted);
        loop {
            tokio::time::sleep(Duration::from_secs(1)).await;
            match self.connect(link).await {
                Err(_) if since.elapsed() < RECONNECT_WAIT => {}
                result => return result,
            }
        }
    }
}

/// Why the other side closed `conn`, in the user's words.
fn closed_reason(conn: &Connection, link: Use) -> Option<anyhow::Error> {
    use crate::{i18n::tr, net};
    let Some(iroh::endpoint::ConnectionError::ApplicationClosed(reason)) = conn.close_reason() else { return None };
    let text = match reason.error_code.into_inner() as u32 {
        net::CLOSE_NOT_MET if link == Use::Browse && reason.reason != net::BAD_PROOF.as_bytes() => tr(
            "对方的 DeskLink 版本太旧，或者已经删除了这台电脑",
            "The other computer runs an older DeskLink, or has removed this computer",
        ).into(),
        net::CLOSE_DENIED if link == Use::Browse => tr(
            "对方没有把这台电脑加为自己的设备，不能浏览文件",
            "This computer is not one of the other computer's own devices, so it can't browse files there",
        ).into(),
        code => net::close_reason_text(code, &reason.reason),
    };
    Some(anyhow!(text))
}

async fn start(c: &Connection, request: Request) -> Result<(SendStream, RecvStream, Reply)> {
    let (mut out, mut input) = timeout(IO_WAIT, c.open_bi()).await??;
    send(&mut out, request.encode()?).await?;
    let response = Reply::decode(read(&mut input).await?)?;
    Ok((out, input, response))
}

async fn exchange(c: &Connection, request: Request) -> Result<Reply> {
    let (_, _, answer) = start(c, request).await?;
    if let Reply::Error { code, message } = answer { return Err(remote_error(code, message)); }
    Ok(answer)
}

#[derive(Debug)]
struct RemoteError { code: u16, message: String }

impl std::fmt::Display for RemoteError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "{} (code {})", self.message, self.code)
    }
}

impl std::error::Error for RemoteError {}

fn remote_error(code: u16, message: String) -> anyhow::Error {
    RemoteError { code, message }.into()
}

/// An error of reading or writing files, in the user's words.
fn user_text(e: &anyhow::Error) -> String {
    use crate::i18n::tr;
    use std::io::ErrorKind;
    if let Some(error) = e.downcast_ref::<RemoteError>() {
        return match error.code {
            403 => tr("对方电脑不允许访问这个位置", "The other computer doesn't allow access to this location").into(),
            404 => tr("对方电脑上找不到这个位置", "This location no longer exists on the other computer").into(),
            507 => tr("对方电脑的磁盘空间不足", "The other computer is out of disk space").into(),
            _ => error.to_string(),
        };
    }
    match e.downcast_ref::<std::io::Error>().map(|e| e.kind()) {
        Some(ErrorKind::PermissionDenied) => tr("没有权限访问本机的这个位置", "No permission to access this location here").into(),
        Some(ErrorKind::NotFound) => tr("本机上找不到这个位置", "This location no longer exists here").into(),
        Some(ErrorKind::StorageFull) => tr("本机的磁盘空间不足", "This computer is out of disk space").into(),
        _ => format!("{e:#}"),
    }
}

pub(crate) async fn collect(
    c: &Connection, unacked: &Mutex<HashMap<EndpointId, u128>>,
    dest: impl Fn() -> Result<PathBuf>, valid: impl AsyncFn() -> bool,
    allow_text: impl AsyncFn() -> bool, receive_text: impl Fn(String) -> bool,
) -> Result<()> {
    ensure!(valid().await, "file permission changed");
    let Reply::Pending(mut offers) = exchange(c, Request::Pending).await? else { bail!("unexpected file offer type") };
    // Only one pull runs per peer, and a failed receipt stops the batch.
    let peer = c.remote_id();
    let ack = async |id| -> Result<()> {
        ensure!(exchange(c, Request::Ack { id }).await? == Reply::Done, "receipt not confirmed");
        unacked.lock().unwrap().remove(&peer);
        Ok(())
    };
    let previous = unacked.lock().unwrap().get(&peer).copied();
    if let Some(id) = previous {
        if let Some(index) = offers.iter().position(|o| o.id == id) {
            ensure!(valid().await, "file permission changed");
            ack(id).await?;
            offers.remove(index);
        } else {
            unacked.lock().unwrap().remove(&peer);
        }
    }
    let mut root = None;
    for Offer { id, name, len, modified_ms, kind } in offers {
        ensure!(valid().await, "file permission changed");
        if kind == EntryKind::Text {
            if !allow_text().await { continue; }
        } else {
            ensure!(kind == EntryKind::File, "expected an individual file");
            platform::validate(&name)?;
            if root.is_none() { root = Some(dest()?); }
        }
        let (_, mut input, response) = start(c, Request::GetInit { id, offset: 0 }).await?;
        match response {
            Reply::Error { code: 410, .. } => { crate::log!("文件已失效"); continue; }
            Reply::Error { code, message } => return Err(remote_error(code, message)),
            Reply::Text(text) if kind == EntryKind::Text => {
                ensure!(text.len() as u64 == len && text.starts_with(&name), "text preview mismatch");
                if !valid().await || !allow_text().await || !receive_text(text) { continue; }
            }
            _ => {
                ensure!(kind == EntryKind::File && response == Reply::Ready { len, modified_ms, resume_offset: 0 }, "file fingerprint mismatch");
                let mut part = Part::create(&root.as_ref().unwrap().join(&name), len)?;
                receive_file(&mut input, Some(&mut part), len, 0, |_| {}).await?;
                part.sync(len)?;
                ensure!(valid().await, "file permission changed");
                part.publish()?;
            }
        }
        unacked.lock().unwrap().insert(peer, id);
        ack(id).await?;
    }
    Ok(())
}

impl Client {
    async fn perform(&self, id: u128, task: Task, active: &mut Option<(FileLink, u128)>) -> Result<()> {
        let link = task.link();
        match task {
            Task::Upload { sources, into } => self.upload(id, sources, into, active).await,
            Task::Text(text) => {
                let conn = self.connect(link).await?;
                self.change(id, |job| job.state = TransferState::Running);
                ensure!(exchange(&conn, Request::PutText { id, text }).await? == Reply::Done, "text receipt not confirmed");
                Ok(())
            }
            Task::Download { folder, items, dest } => self.download(id, &folder, items, &dest).await,
        }
    }

    async fn upload(
        &self, id: u128, sources: Vec<PathBuf>, into: Option<String>, active: &mut Option<(FileLink, u128)>,
    ) -> Result<()> {
        let link = if into.is_some() { Use::Browse } else { Use::Send };
        let dest = FilePath { relative: String::new() };
        let mut pending = VecDeque::new();
        for local in sources {
            let name = local.file_name().and_then(|s| s.to_str()).context("invalid source")?;
            let remote = child(&dest, name)?;
            pending.push_back((local, remote, None));
        }
        let mut plan = Vec::new();
        let (mut total, mut skipped) = (0u64, 0usize);
        while let Some((local, remote, meta)) = pending.pop_front() {
            ensure!(plan.len() + pending.len() + skipped < 100_000 && remote.relative.matches('/').count() <= 64,
                "folder too large or deeply nested");
            let scan = (|| -> Result<_> {
                let (folder, len) = match meta {
                    Some(stamp) => stamp,
                    None if Dir::open(&local, false).is_ok() => (true, 0),
                    None => (false, Dir::source(&local)?.1.len),
                };
                if folder {
                    let (entries, omitted) = Dir::open(&local, false)?.entries()?;
                    skipped += omitted;
                    for (name, directory, size) in entries {
                        pending.push_back((local.join(&name), child(&remote, &name)?, Some((directory, size))));
                    }
                }
                Ok((folder, len))
            })();
            match scan {
                Ok((folder, len)) => {
                    total = total.checked_add(len).context("transfer size overflow")?;
                    plan.push((local, remote, folder, len));
                }
                Err(e) if skipped_io(&e) => skipped += 1,
                Err(e) => return Err(e),
            }
        }
        ensure!(!plan.is_empty(), "没有可发送的文件");
        let count = plan.len() + skipped;
        let mut done = 0;
        self.change(id, |item| item.bytes_total = total);
        // A new connection per batch: trusting a previous send must not silently approve this one.
        let mut conn = self.connect(link).await?;
        for (local, remote, directory, len) in plan {
            let file_id = nonce()?;
            let mut original = None;
            let mut interrupted = None;
            let mut last = Instant::now();
            loop {
                *active = Some((conn.clone(), file_id));
                let result = async {
                    let mut source = if directory { None } else { Some(Dir::source(&local)?) };
                    let modified_ms = if let Some((file, stamp)) = &source {
                        ensure!(stamp.len == len && original.get_or_insert_with(|| stamp.clone()) == stamp, "upload source changed");
                        platform::modified(&file.metadata()?)?
                    } else { 0 };
                    let kind = if directory { EntryKind::Directory } else { EntryKind::File };
                    let file = remote.clone();
                    let (mut out, mut input, answer) = start(&conn, match into.clone() {
                        Some(dir) => Request::PutInto { dir, id: file_id, file, len, modified_ms, kind },
                        None => Request::PutInit { id: file_id, file, len, modified_ms, kind },
                    }).await?;
                    if let Reply::Error { code, message } = answer { return Err(remote_error(code, message)); }
                    let Reply::Ready { len: size, modified_ms: time, resume_offset } = answer else { bail!("expected Ready") };
                    ensure!(size == len && modified_ms == time, "upload identity mismatch");
                    self.change(id, |job| job.state = TransferState::Running);
                    if let Some((file, stamp)) = &mut source {
                        send_file(&mut out, file, stamp, resume_offset, |offset| {
                            if last.elapsed() >= Duration::from_millis(125) {
                                last = Instant::now();
                                self.change(id, |job| job.bytes_done = done + offset);
                            }
                        }).await?;
                    } else {
                        send(&mut out, Frame { kind: Kind::Finish, payload: Bytes::new() }).await?;
                    }
                    let stored = Reply::decode(read(&mut input).await?)?;
                    if let Reply::Error { code, message } = stored { return Err(remote_error(code, message)); }
                    let Reply::Stored { file } = stored else { bail!("missing upload confirmation") };
                    done += len;
                    self.change(id, |item| {
                        item.bytes_done = done;
                        if count == 1 { item.label = file.relative; }
                    });
                    Ok::<_, anyhow::Error>(())
                }.await;
                match result {
                    Ok(()) => break,
                    Err(e) if skipped_io(&e) => { skipped += 1; break; }
                    Err(e) => conn = self.reconnect(id, &conn, e, &mut interrupted, link).await?,
                }
            }
            *active = None;
        }
        self.report_skipped(skipped, count)
    }

    fn report_skipped(&self, skipped: usize, count: usize) -> Result<()> {
        if skipped > 0 {
            let msg = format!("{}: {skipped}", crate::i18n::tr("已跳过无法访问的文件或目录", "Skipped inaccessible files or folders"));
            ensure!(skipped < count, "{msg}");
            self.error(msg);
        }
        Ok(())
    }

    async fn places(&self) -> Result<Vec<Place>> {
        let conn = self.connect(Use::Browse).await?;
        let request = Request::List { path: String::new(), recursive: false };
        let result = match exchange(&conn, request).await {
            Ok(Reply::Places(places)) => return Ok(places),
            Ok(Reply::Error { code, message }) => Err(remote_error(code, message)),
            Ok(_) => Err(anyhow!("unexpected list of places")),
            Err(e) => Err(e),
        };
        result.map_err(|e| closed_reason(&conn, Use::Browse).unwrap_or(e))
    }

    async fn list(&self, path: &str, recursive: bool) -> Result<browse::Listing> {
        let conn = self.connect(Use::Browse).await?;
        let result = async {
            let request = Request::List { path: path.to_owned(), recursive };
            let (_out, mut input, mut answer) = start(&conn, request).await?;
            let mut listing = browse::Listing::default();
            loop {
                let (items, skipped, more) = match answer {
                    Reply::Entries { items, skipped, more } => (items, skipped, more),
                    Reply::Error { code, message } => return Err(remote_error(code, message)),
                    _ => bail!("unexpected folder contents"),
                };
                listing.items.extend(items);
                listing.skipped = skipped;
                ensure!(listing.items.len() <= browse::MAX_ENTRIES, "folder too large");
                if !more { return Ok(listing); }
                answer = Reply::decode(read(&mut input).await?)?;
            }
        }.await;
        result.map_err(|e| closed_reason(&conn, Use::Browse).unwrap_or(e))
    }

    async fn download(&self, id: u128, folder: &str, items: Vec<Entry>, dest: &Path) -> Result<()> {
        let (mut plan, mut skipped) = (Vec::new(), 0);
        for item in items {
            let inner = if item.kind == EntryKind::Directory {
                self.list(&browse::join(folder, &item.name), true).await?
            } else {
                browse::Listing::default()
            };
            skipped += inner.skipped as usize;
            let top = item.name.clone();
            plan.push(item);
            plan.extend(inner.items.into_iter().map(|entry| Entry { name: format!("{top}/{}", entry.name), ..entry }));
        }
        let count = plan.len() + skipped;
        let mut fetch = Fetching {
            client: self, id, conn: self.connect(Use::Browse).await?, last: Instant::now(), done: 0,
            total: plan.iter().fold(0, |sum, entry| sum.saturating_add(entry.len)),
        };
        self.change(id, |job| (job.bytes_total, job.state) = (fetch.total, TransferState::Running));
        for entry in plan {
            // The names are the other computer's: `resolve` keeps them below `dest`.
            let Ok(target) = platform::resolve(dest, &entry.name) else {
                skipped += 1;
                continue;
            };
            let result = if entry.kind == EntryKind::Directory {
                Dir::open(&target, true).map(|_| target)
            } else {
                fetch.file(&browse::join(folder, &entry.name), entry.len, &target).await
            };
            match result {
                Ok(saved) => self.change(id, |job| {
                    job.bytes_done = fetch.done;
                    if count == 1 && let Some(name) = saved.file_name().and_then(|name| name.to_str()) {
                        job.label = name.to_owned();
                    }
                }),
                Err(e) if e.downcast_ref::<RemoteError>().is_some_and(|e| matches!(e.code, 403 | 404)) => skipped += 1,
                Err(e) => return Err(e),
            }
        }
        self.report_skipped(skipped, count)
    }
}

/// A download under way: one connection, one file at a time.
struct Fetching<'a> {
    client: &'a Client,
    id: u128,
    conn: FileLink,
    last: Instant,
    done: u64,
    total: u64,
}

impl Fetching<'_> {
    /// `listed`: its size in the folder's list, already counted in `total`.
    async fn file(&mut self, path: &str, listed: u64, target: &Path) -> Result<PathBuf> {
        let mut counted = listed;
        let mut kept: Option<(Part, u64, i64)> = None;
        let mut interrupted = None;
        loop {
            match self.attempt(path, &mut counted, target, &mut kept).await {
                Ok(Some(saved)) => {
                    self.done += counted;
                    return Ok(saved);
                }
                // The source changed since the cut: once more from its start.
                Ok(None) => kept = None,
                Err(e) if e.is::<RemoteError>() || e.is::<std::io::Error>() => return Err(e),
                Err(e) => {
                    let (client, conn) = (self.client, self.conn.clone());
                    self.conn = client.reconnect(self.id, &conn, e, &mut interrupted, Use::Browse).await?;
                }
            }
        }
    }

    async fn attempt(
        &mut self, path: &str, counted: &mut u64, target: &Path, kept: &mut Option<(Part, u64, i64)>,
    ) -> Result<Option<PathBuf>> {
        let (offset, len, modified_ms) = match kept {
            Some((part, len, modified_ms)) => (part.file.metadata()?.len(), *len, *modified_ms),
            None => (0, 0, 0),
        };
        let request = Request::Fetch { path: path.to_owned(), offset, len, modified_ms };
        let (_out, mut input, answer) = start(&self.conn, request).await?;
        let (len, modified_ms) = match answer {
            Reply::Ready { len, modified_ms, resume_offset } if resume_offset == offset => (len, modified_ms),
            Reply::Error { code: 412, .. } if offset > 0 => return Ok(None),
            Reply::Error { code, message } => return Err(remote_error(code, message)),
            _ => bail!("expected Ready"),
        };
        if offset == 0 {
            *kept = Some((Part::create(target, len)?, len, modified_ms));
        }
        self.total = (self.total - *counted).saturating_add(len);
        *counted = len;
        let (client, id, total) = (self.client, self.id, self.total);
        client.change(id, |job| (job.bytes_total, job.state) = (total, TransferState::Running));
        let part = &mut kept.as_mut().context("no file to write to")?.0;
        let (done, last) = (self.done, &mut self.last);
        receive_file(&mut input, Some(part), len, offset, |offset| {
            if last.elapsed() >= Duration::from_millis(125) {
                *last = Instant::now();
                client.change(id, |job| job.bytes_done = done + offset);
            }
        }).await?;
        part.sync(len)?;
        part.publish().map(Some)
    }
}

/// The other computer's folders, for the file window.
#[derive(Clone)]
pub(crate) struct Browser(Arc<Client>);

impl Browser {
    pub(crate) fn new<F>(
        peer: EndpointId, on_event: impl Fn(FileUiEvent) + Send + Sync + 'static,
        dial: impl Fn(EndpointId) -> F + Send + Sync + 'static,
    ) -> Self where F: Future<Output = Result<FileLink>> + Send + 'static {
        Self(Client::new(peer, Arc::new(move |id| Box::pin(dial(id))), Arc::new(on_event)))
    }

    /// The disks and the user's folders. The error is what the user is told, as `list`'s.
    pub(crate) async fn places(&self) -> Result<Vec<Place>, String> {
        self.0.places().await.map_err(|e| user_text(&e))
    }

    pub(crate) async fn list(&self, path: &str) -> Result<browse::Listing, String> {
        self.0.list(path, false).await.map_err(|e| user_text(&e))
    }

    /// Called on a tokio runtime, as `fetch`. `id` names the transfer in the events.
    pub(crate) fn send(&self, id: u128, sources: Vec<PathBuf>, folder: String) -> Result<()> {
        self.0.enqueue(id, Task::Upload { sources, into: Some(folder) })
    }

    pub(crate) fn fetch(&self, id: u128, folder: String, items: Vec<Entry>, dest: PathBuf) -> Result<()> {
        self.0.enqueue(id, Task::Download { folder, items, dest })
    }

    pub(crate) fn cancel(&self, id: u128) {
        if let Some((_, cancel)) = self.0.jobs.lock().unwrap().iter().find(|(item, _)| item.id == id) {
            cancel.notify_one();
        }
    }
}

/// `Browser::places` for this computer.
pub(crate) fn places_here() -> Result<Vec<Place>, String> {
    crate::term_proc::as_file_user(false, |home| Ok(places::list(home))).map_err(|e| user_text(&e))
}

/// `Browser::list` for this computer.
pub(crate) fn list_here(path: &str) -> Result<browse::Listing, String> {
    browse::list(path).map_err(|e| user_text(&e))
}

fn skipped_io(e: &anyhow::Error) -> bool {
    e.downcast_ref::<std::io::Error>().is_some_and(|e|
        matches!(e.kind(), std::io::ErrorKind::PermissionDenied | std::io::ErrorKind::NotFound)
        || cfg!(windows) && matches!(e.raw_os_error(), Some(32 | 33)))
}

/// 两个本机端点，以及从第一个到第二个的 `count` 条文件连接。
#[cfg(any(test, all(target_os = "macos", feature = "preview")))]
pub(crate) async fn loopback_links(count: usize) -> Result<(Vec<(Connection, Connection)>, [iroh::Endpoint; 2])> {
    use iroh::{Endpoint, RelayMode, endpoint::presets::Minimal};
    let bind = || Endpoint::builder(Minimal).alpns(vec![FILES_ALPN.to_vec()])
        .relay_mode(RelayMode::Disabled).bind_addr("127.0.0.1:0");
    let (near, far) = tokio::try_join!(bind()?.bind(), bind()?.bind())?;
    let addr = far.bound_sockets().into_iter().find(|a| a.is_ipv4() && a.ip().is_loopback()).context("addr")?;
    let mut links = Vec::new();
    for _ in 0..count {
        let (client, server) = tokio::join!(
            near.connect(crate::net::dial_addr(far.id(), &[addr], &[]), FILES_ALPN),
            async { anyhow::Ok(far.accept().await.context("closed")?.await?) },
        );
        links.push((client?, server?));
    }
    Ok((links, [near, far]))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn file_remote_refusals_are_not_local_io_skips() {
        for code in [403, 404] {
            let error = remote_error(code, "remote refused".into());
            assert!(!skipped_io(&error));
            assert_eq!(error.downcast_ref::<RemoteError>().unwrap().code, code);
        }
        assert!(skipped_io(&std::io::Error::from(std::io::ErrorKind::NotFound).into()));
    }
    use api::{FileCommand, FileTransferHandle, FileUiEvent, TransferState};
    use std::fs;

    fn test_dir() -> PathBuf {
        let dir = std::env::temp_dir().join(format!("rc-files-{:032x}", nonce().unwrap()));
        fs::create_dir(&dir).unwrap();
        #[cfg(unix)]
        let dir = dir.canonicalize().unwrap();
        dir
    }

    #[test]
    fn upload_names_are_confined_and_existing_files_are_never_overwritten() -> Result<()> {
        let dir = test_dir();
        for name in ["../escape", "D:drive", "a/../b", "a/COM1.log", "a/NUL", "f:stream", "a/.x.rcpart", "a. "] {
            assert!(platform::resolve(&dir, name).is_err(), "{name}");
        }
        let path = dir.join("sample.txt");
        fs::write(&path, b"first")?;
        let mut part = Part::create(&path, 3)?;
        part.file.write_all(b"two")?;
        part.sync(3)?;
        let new = part.publish()?;
        drop(part);
        assert_eq!(fs::read(&path)?, b"first");
        assert_eq!(fs::read(&new)?, b"two");
        drop(Part::create(&path, 19)?);
        assert_eq!(fs::read_dir(&dir)?.count(), 2);
        fs::remove_dir_all(dir)?;
        Ok(())
    }

    fn names(listing: &browse::Listing) -> Vec<&str> {
        let mut names: Vec<&str> = listing.items.iter().map(|item| item.name.as_str()).collect();
        names.sort_unstable();
        names
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn browsing_lists_downloads_and_sends_into_a_chosen_folder() -> Result<()> {
        let root = test_dir();
        let [theirs, saved, mine] = ["theirs", "saved", "mine"].map(|name| root.join(name));
        for path in [&theirs, &saved, &mine] { fs::create_dir(path)?; }
        fs::create_dir_all(theirs.join("docs/deep/empty"))?;
        let data: Vec<u8> = (0..MAX_CHUNK * 3 + 17).map(|i| (i % 251) as u8).collect();
        fs::write(theirs.join("docs/deep/big.bin"), &data)?;
        fs::write(theirs.join("docs/a.txt"), b"one")?;
        fs::write(theirs.join("b.txt"), b"two")?;
        fs::write(mine.join("b.txt"), b"mine")?;

        let (links, _endpoints) = loopback_links(1).await?;
        let (conn, server) = links.into_iter().next().context("link")?;
        let configured = saved.to_str().map(str::to_owned);
        let host = tokio::spawn(async move {
            Host::default().serve(&server, server.remote_id(), false, configured, Purpose::Browse, async || Some(true)).await
        });
        let (events, mut inbox) = tokio::sync::mpsc::unbounded_channel();
        let link = conn.clone();
        let browser = Browser::new(conn.remote_id(), move |event| { let _ = events.send(event); }, move |_| {
            let link = link.clone();
            async move { Ok(FileLink::direct(link)) }
        });
        let listed = async |path: &str| browser.list(path).await.map_err(|e| anyhow!(e));
        let there = theirs.to_str().context("path")?.to_owned();

        assert!(browser.places().await.is_ok_and(|places| !places.is_empty()));
        let top = listed(&there).await?;
        assert_eq!(names(&top), ["b.txt", "docs"]);
        assert_eq!(browser.list(&browse::join(&there, "gone")).await.unwrap_err(),
            crate::i18n::tr("对方电脑上找不到这个位置", "This location no longer exists on the other computer"));
        let all = browser.0.list(&there, true).await?;
        assert_eq!(names(&all), ["b.txt", "docs", "docs/a.txt", "docs/deep", "docs/deep/big.bin", "docs/deep/empty"]);

        browser.fetch(1, there.clone(), top.items, mine.clone())?;
        browser.send(2, vec![mine.join("b.txt")], browse::join(&there, "docs"))?;
        let total = data.len() as u64 + 6;
        timeout(Duration::from_secs(12), async {
            let mut finished = Vec::new();
            while finished.len() < 2 {
                match inbox.recv().await.context("browser stopped")? {
                    FileUiEvent::Jobs { jobs, .. } => for job in jobs {
                        assert!(job.bytes_done <= job.bytes_total);
                        if matches!(job.state, TransferState::Complete) && !finished.contains(&job.id) {
                            assert_eq!(job.bytes_done, if job.id == 1 { total } else { 4 });
                            finished.push(job.id);
                        }
                    }
                    event => bail!("{event:?}"),
                }
            }
            assert_eq!(finished, [1, 2]);
            Ok(())
        }).await??;
        assert_eq!(fs::read(mine.join("docs/deep/big.bin"))?, data);
        assert_eq!(fs::read(mine.join("docs/a.txt"))?, b"one");
        assert!(mine.join("docs/deep/empty").is_dir());
        // 同名文件不覆盖
        assert_eq!(fs::read(mine.join("b.txt"))?, b"mine");
        assert_eq!(fs::read(mine.join("b (1).txt"))?, b"two");
        assert_eq!(fs::read(theirs.join("docs/b.txt"))?, b"mine");
        assert_eq!(fs::read_dir(&saved)?.count(), 0);
        conn.close(0u32.into(), b"");
        timeout(Duration::from_secs(5), host).await???;
        fs::remove_dir_all(root)?;
        Ok(())
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn transfers_of_a_window_go_in_the_order_they_were_added() -> Result<()> {
        let root = test_dir();
        let source = root.join("a.txt");
        fs::write(&source, b"a")?;
        let (events, mut inbox) = tokio::sync::mpsc::unbounded_channel();
        let browser = Browser::new(iroh::SecretKey::generate().public(), move |event| { let _ = events.send(event); },
            |_| async { Err::<FileLink, _>(anyhow!("offline")) });
        let ids: Vec<u128> = (1..=40).collect();
        for &id in &ids { browser.send(id, vec![source.clone()], "/".into())?; }
        let mut ended = Vec::new();
        timeout(Duration::from_secs(12), async {
            while ended.len() < ids.len() {
                let FileUiEvent::Jobs { jobs, .. } = inbox.recv().await.context("browser stopped")? else { continue };
                for job in jobs {
                    if matches!(job.state, TransferState::Failed) && !ended.contains(&job.id) { ended.push(job.id); }
                }
            }
            anyhow::Ok(())
        }).await??;
        assert_eq!(ended, ids);
        fs::remove_dir_all(root)?;
        Ok(())
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn each_kind_of_connection_keeps_to_its_requests_and_fetching_resumes() -> Result<()> {
        let root = test_dir();
        let source = root.join("a.bin");
        fs::write(&source, b"abcdef")?;
        let path = source.to_str().context("path")?.to_owned();
        let (links, _endpoints) = loopback_links(2).await?;
        let mut tasks = Vec::new();
        let mut conns = Vec::new();
        for ((conn, server), purpose) in links.into_iter().zip([Purpose::Upload, Purpose::Browse]) {
            let configured = root.to_str().map(str::to_owned);
            tasks.push(tokio::spawn(async move {
                Host::default().serve(&server, server.remote_id(), false, configured, purpose, async || Some(true)).await
            }));
            conns.push(conn);
        }
        let [sending, browsing] = &conns[..] else { bail!("two connections") };
        let refused = async |conn: &Connection, request: Request| {
            Ok::<_, anyhow::Error>(matches!(start(conn, request).await?.2, Reply::Error { .. }))
        };
        let fetch = |offset, len, modified_ms| Request::Fetch { path: path.clone(), offset, len, modified_ms };
        let put = Request::PutInit { id: 1, file: FilePath { relative: "x".into() },
            len: 1, modified_ms: 1, kind: EntryKind::File };
        assert!(refused(sending, Request::List { path: String::new(), recursive: false }).await?);
        assert!(refused(sending, fetch(0, 0, 0)).await?);
        assert!(refused(browsing, put).await?);

        let (_out, mut input, answer) = start(browsing, fetch(0, 0, 0)).await?;
        let Reply::Ready { len: 6, modified_ms, resume_offset: 0 } = answer else { bail!("{answer:?}") };
        assert_eq!(read(&mut input).await?.payload.as_ref(), b"abcdef");
        let (_out, mut input, answer) = start(browsing, fetch(4, 6, modified_ms)).await?;
        assert_eq!(answer, Reply::Ready { len: 6, modified_ms, resume_offset: 4 });
        assert_eq!(read(&mut input).await?.payload.as_ref(), b"ef");
        fs::write(&source, b"changed!")?;
        let answer = start(browsing, fetch(4, 6, modified_ms)).await?.2;
        assert!(matches!(answer, Reply::Error { code: 412, .. }));
        for conn in &conns { conn.close(0u32.into(), b""); }
        for task in tasks { timeout(Duration::from_secs(5), task).await???; }
        fs::remove_dir_all(root)?;
        Ok(())
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn loopback_push_empty_folder_and_resume() -> Result<()> {
        use iroh::{Endpoint, RelayMode, endpoint::presets::Minimal};
        let root = test_dir();
        let dest = root.join("dest");
        let source = root.join("source");
        for path in [&dest, &source] { fs::create_dir(path)?; }
        fs::create_dir(source.join("empty"))?;
        let data = vec![0x67; MAX_CHUNK + 31];
        fs::write(source.join("sample.bin"), &data)?;
        fs::write(source.join("b.txt"), b"new")?;
        let bind = || Endpoint::builder(Minimal).alpns(vec![FILES_ALPN.to_vec()])
            .relay_mode(RelayMode::Disabled).bind_addr("127.0.0.1:0").unwrap().bind();
        let (a, b) = tokio::try_join!(bind(), bind())?;
        let peer = b.id();
        let addr = b.bound_sockets().into_iter().find(|a| a.is_ipv4() && a.ip().is_loopback()).unwrap();
        let (client, server) = tokio::join!(
            a.connect(crate::net::dial_addr(peer, &[addr], &[]), FILES_ALPN),
            async { b.accept().await.unwrap().await.unwrap() },
        );
        let conn = client?;
        assert_eq!(server.remote_id(), a.id());
        let host = Host::default();
        let target = dest.to_str().unwrap().to_owned();
        let allowed = Arc::new(std::sync::atomic::AtomicBool::new(true));
        let grant = allowed.clone();
        let task = tokio::spawn(async move {
            host.serve(&server, server.remote_id(), false, Some(target), Purpose::Upload, async move || {
                grant.load(std::sync::atomic::Ordering::SeqCst).then_some(true)
            }).await
        });
        let (handle, rx) = FileTransferHandle::channel();
        let (events, mut inbox) = tokio::sync::mpsc::unbounded_channel();
        let c = conn.clone();
        let worker = tokio::spawn(run(rx, move |ev| { let _ = events.send(ev); }, move |_| {
            let c = c.clone();
            async move { Ok(FileLink::direct(c)) }
        }, |_| Ok(None)));
        handle.request(FileCommand::Send { peer, sources: vec![source] })?;
        let total = data.len() as u64 + 3;
        timeout(Duration::from_secs(12), async {
            loop {
                match inbox.recv().await.expect("file client stopped") {
                    FileUiEvent::Text { .. } => panic!("unexpected text"),
                    FileUiEvent::Error { message, .. } => bail!("file client: {message}"),
                    FileUiEvent::Jobs { jobs, .. } => for job in jobs {
                        if job.bytes_total != 0 { assert_eq!(job.bytes_total, total); }
                        assert!(job.bytes_done <= job.bytes_total);
                        if matches!(job.state, TransferState::Complete) {
                            assert_eq!(job.bytes_done, total);
                            return Ok::<_, anyhow::Error>(());
                        }
                    }
                }
            }
        }).await??;
        assert!(dest.join("source/empty").is_dir());
        assert_eq!(fs::read(dest.join("source/sample.bin"))?, data);
        let put = Request::PutInit { id: 7, file: FilePath { relative: "resume".into() },
            len: 6, modified_ms: 31, kind: EntryKind::File };
        let (mut tx, mut rx, response) = start(&conn, put.clone()).await?;
        assert!(matches!(response, Reply::Ready { resume_offset: 0, .. }));
        send(&mut tx, Frame { kind: Kind::Data, payload: Bytes::from_static(b"abc") }).await?;
        tx.finish()?;
        assert!(matches!(Reply::decode(read(&mut rx).await?)?, Reply::Error { .. }));
        let (mut tx, mut rx, response) = start(&conn, put).await?;
        assert!(matches!(response, Reply::Ready { resume_offset: 3, .. }));
        send(&mut tx, Frame { kind: Kind::Data, payload: Bytes::from_static(b"def") }).await?;
        send(&mut tx, Frame { kind: Kind::Finish, payload: Bytes::new() }).await?;
        assert!(matches!(Reply::decode(read(&mut rx).await?)?, Reply::Stored { .. }));
        assert_eq!(fs::read(dest.join("resume"))?, b"abcdef");
        let cancel = Request::PutInit { id: 8, file: FilePath { relative: "cancel".into() },
            len: 2000, modified_ms: 33, kind: EntryKind::File };
        let (_tx, mut rx, response) = start(&conn, cancel).await?;
        assert!(matches!(response, Reply::Ready { .. }));
        assert_eq!(exchange(&conn, Request::Cancel { id: 8 }).await?, Reply::Done);
        assert!(matches!(Reply::decode(read(&mut rx).await?)?, Reply::Error { code: 499, .. }));
        let wait_for_cleanup = async || {
            while fs::read_dir(&dest).unwrap().flatten().any(|e| e.path().extension().is_some_and(|s| s == "rcpart")) {
                tokio::time::sleep(Duration::from_millis(10)).await;
            }
        };
        timeout(Duration::from_secs(2), wait_for_cleanup()).await?;
        assert!(!dest.join("cancel").exists());
        drop(handle);
        worker.await?;
        let revoked = Request::PutInit { id: 9, file: FilePath { relative: "revoked".into() },
            len: 0, modified_ms: 0, kind: EntryKind::File };
        let (mut tx, _rx, response) = start(&conn, revoked).await?;
        assert!(matches!(response, Reply::Ready { .. }));
        allowed.store(false, std::sync::atomic::Ordering::SeqCst);
        let _ = send(&mut tx, Frame { kind: Kind::Finish, payload: Bytes::new() }).await;
        assert!(matches!(timeout(Duration::from_secs(5), conn.closed()).await?,
            iroh::endpoint::ConnectionError::ApplicationClosed(c)
                if c.error_code.into_inner() == u64::from(crate::net::CLOSE_DENIED)));
        timeout(Duration::from_secs(5), task).await???;
        timeout(Duration::from_secs(2), wait_for_cleanup()).await?;
        assert!(!dest.join("revoked").exists());
        fs::remove_dir_all(root)?;
        Ok(())
    }
}
