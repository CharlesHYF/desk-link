//! Updating the app from inside: the node downloads the package of a newer
//! release, checks it and starts the updater, a process of its own that
//! replaces the app and puts the old version back when the new one does not
//! come up. What is replaced and how differs: `installer` runs the Windows
//! setup, `bundle` swaps the macOS app.

use std::{
    ffi::OsString,
    io::{self, Read as _, Write as _},
    path::{Path, PathBuf},
    process::{Command, Stdio},
    time::{Duration, Instant},
};

use anyhow::{Context, Result, anyhow, bail};
use clap::Args;
use rc_ident::{PublicKey, Signature};
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

pub use crate::release::{APP_VERSION, GITHUB_URL, manifest_urls};

#[cfg(target_os = "macos")]
#[path = "update/bundle.rs"]
mod platform;
#[cfg(windows)]
#[path = "update/installer.rs"]
mod platform;

/// A test build may carry a key of its own, to update from a server of its own.
const UPDATE_PUBLIC_KEY_HEX: &str = match option_env!("RC_UPDATE_PUBLIC_KEY") {
    Some(key) => key,
    None => "4b1c40b9d864c423121bb5c2825a2ad6580fe7036d49c181ea1fa8d9fa055c57",
};

const CHECK_TIMEOUT: Duration = Duration::from_secs(10);
/// For an update this computer's user started.
pub const DOWNLOAD_LIMIT: Duration = Duration::from_secs(30 * 60);
/// For one a controller started: strictly under its 190 s reply wait.
#[cfg(windows)]
pub const REMOTE_DOWNLOAD_LIMIT: Duration = Duration::from_secs(150);
/// A download that brings nothing for this long has failed.
const DOWNLOAD_STALL: Duration = Duration::from_secs(30);
const READY_TIMEOUT: Duration = Duration::from_secs(30);
/// How long after an update the window still says how it went.
const RECENT_OUTCOME: Duration = Duration::from_secs(3 * 60);

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct Manifest {
    pub version: String,
    pub sha256: String,
    #[serde(default)]
    pub notes: String,
    pub urls: Vec<String>,
    pub sig: String,
}

#[derive(Clone, Debug)]
pub enum CheckResult {
    UpToDate { current: String },
    Available(Manifest),
}

/// How far an update is, as the node tells the window.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Phase {
    #[default]
    Idle,
    Checking,
    Downloading,
    Installing,
    Failed,
    /// This version came with an update a moment ago.
    Installed,
    /// The new version did not come up: this is the old one again.
    Restored,
}

impl Phase {
    const ALL: [(Self, &'static str); 7] = [
        (Self::Idle, "idle"),
        (Self::Checking, "checking"),
        (Self::Downloading, "downloading"),
        (Self::Installing, "installing"),
        (Self::Failed, "failed"),
        (Self::Installed, "installed"),
        (Self::Restored, "restored"),
    ];

    pub fn is_running(self) -> bool {
        matches!(self, Self::Checking | Self::Downloading | Self::Installing)
    }

    fn name(self) -> &'static str {
        Self::ALL.iter().find(|(phase, _)| *phase == self).map_or("idle", |(_, name)| name)
    }

    fn parse(name: &str) -> Self {
        Self::ALL.iter().find(|(_, known)| *known == name).map_or(Self::Idle, |(phase, _)| *phase)
    }
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Progress {
    pub phase: Phase,
    pub version: String,
    pub done: u64,
    /// 0: not known.
    pub total: u64,
    pub problem: String,
}

impl Progress {
    pub fn failed(problem: &str) -> Self {
        Self { phase: Phase::Failed, problem: problem.into(), ..Self::default() }
    }

    /// The line of the node's snapshot, without the line's name.
    pub fn line(&self) -> String {
        let problem = self.problem.replace(['\t', '\r', '\n'], " ");
        format!("{}\t{}\t{}\t{}\t{problem}", self.phase.name(), self.version, self.done, self.total)
    }

    pub fn parse(fields: &[&str]) -> Self {
        let text = |i: usize| fields.get(i).copied().unwrap_or("");
        Self {
            phase: Phase::parse(text(0)),
            version: text(1).into(),
            done: text(2).parse().unwrap_or(0),
            total: text(3).parse().unwrap_or(0),
            problem: text(4).into(),
        }
    }
}

#[derive(Args)]
pub struct UpdateArgs {
    /// Only check for a new version without downloading or installing.
    #[arg(long)]
    pub check: bool,
    /// Install without asking for confirmation.
    #[arg(short = 'y', long)]
    pub yes: bool,
}

/// What the updater gets from the node that downloaded the package.
#[derive(Args)]
pub struct ApplyUpdateArgs {
    #[arg(long)]
    package: PathBuf,
    #[arg(long)]
    sha256: String,
    #[arg(long)]
    version: String,
    /// Where the outcome goes: the node's data directory.
    #[arg(long)]
    state_dir: PathBuf,
    /// The node, which ends first.
    #[arg(long, default_value_t = 0)]
    pid: u32,
    #[arg(long)]
    attempt_id: Option<String>,
}

#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
pub struct UpdateResult {
    pub target_version: String,
    pub status: String,
    #[serde(default)]
    pub attempt_id: Option<String>,
    #[serde(default)]
    pub error: String,
    pub ts_unix: u64,
}

fn canonical_payload(version: &str, sha256: &str) -> Vec<u8> {
    let v = version.trim().trim_start_matches('v');
    let h = sha256.trim().to_ascii_lowercase();
    format!("desklink-update-v1\n{v}\n{h}\n").into_bytes()
}

fn decode_hex(s: &str, out: &mut [u8]) -> Result<()> {
    let s = s.trim();
    if s.len() != out.len() * 2 {
        bail!("unexpected hex length: expected {}, got {}", out.len() * 2, s.len());
    }
    for (i, slot) in out.iter_mut().enumerate() {
        let pair = &s[i * 2..i * 2 + 2];
        *slot = u8::from_str_radix(pair, 16).with_context(|| format!("invalid hex at byte {i}"))?;
    }
    Ok(())
}

fn encode_hex(bytes: &[u8]) -> String {
    const HEX: &[u8; 16] = b"0123456789abcdef";
    let mut s = String::with_capacity(bytes.len() * 2);
    for &b in bytes {
        s.push(HEX[(b >> 4) as usize] as char);
        s.push(HEX[(b & 0x0f) as usize] as char);
    }
    s
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct SemVer {
    major: u64,
    minor: u64,
    patch: u64,
    prerelease: bool,
}

impl Ord for SemVer {
    fn cmp(&self, other: &Self) -> std::cmp::Ordering {
        (self.major, self.minor, self.patch, !self.prerelease)
            .cmp(&(other.major, other.minor, other.patch, !other.prerelease))
    }
}

impl PartialOrd for SemVer {
    fn partial_cmp(&self, other: &Self) -> Option<std::cmp::Ordering> {
        Some(self.cmp(other))
    }
}

fn parse_semver(raw: &str) -> Option<SemVer> {
    let s = raw.trim().trim_start_matches('v').split('+').next()?;
    let (core, prerelease) = match s.split_once('-') {
        Some((c, _)) => (c, true),
        None => (s, false),
    };
    let mut parts = core.split('.');
    let major = parts.next()?.parse().ok()?;
    let minor = parts.next()?.parse().ok()?;
    let patch = parts.next()?.parse().ok()?;
    if parts.next().is_some() {
        return None;
    }
    Some(SemVer { major, minor, patch, prerelease })
}

pub fn is_newer(remote: &str, current: &str) -> bool {
    matches!((parse_semver(remote), parse_semver(current)), (Some(r), Some(c)) if r > c)
}

pub fn verify_manifest(manifest: &Manifest) -> Result<()> {
    verify_manifest_with_key(manifest, UPDATE_PUBLIC_KEY_HEX)
}

/// Only https, but for a build made with a download address of its own.
fn is_allowed_url(url: &str) -> bool {
    url.starts_with("https://") || crate::release::TEST_BASE_URL.is_some_and(|base| url.starts_with(base))
}

fn verify_manifest_with_key(manifest: &Manifest, pubkey_hex: &str) -> Result<()> {
    if parse_semver(&manifest.version).is_none() {
        bail!("invalid version in manifest: {}", manifest.version);
    }
    let mut sha = [0u8; 32];
    decode_hex(&manifest.sha256, &mut sha).context("invalid sha256 in manifest")?;
    if !manifest.urls.iter().any(|u| is_allowed_url(u)) {
        bail!("manifest has no https download url");
    }
    let mut pk_bytes = [0u8; 32];
    decode_hex(pubkey_hex, &mut pk_bytes).context("invalid update public key")?;
    let pk = PublicKey::from_bytes(&pk_bytes).map_err(|e| anyhow!("invalid public key: {e}"))?;
    let mut sig_bytes = [0u8; 64];
    decode_hex(&manifest.sig, &mut sig_bytes).context("invalid manifest signature format")?;
    let sig = Signature::from_bytes(&sig_bytes);
    pk.verify(&canonical_payload(&manifest.version, &manifest.sha256), &sig)
        .map_err(|_| anyhow!("manifest signature verification failed"))
}

/// Why no source gave what was asked for, in words for the person updating;
/// the errors themselves go to the log.
fn explain_sources(errors: &[(String, anyhow::Error)]) -> anyhow::Error {
    for (source, error) in errors {
        crate::log!("update: {source}: {error:#}");
    }
    let unreachable =
        || crate::i18n::tr("连不上更新服务器，请检查网络后重试", "Cannot reach the update server; check the network and try again").to_owned();
    anyhow!("{}", errors.first().map_or_else(unreachable, |(_, error)| explain_source(error)))
}

fn explain_source(error: &anyhow::Error) -> String {
    use crate::i18n::tr;
    if let Some(request) = error.downcast_ref::<reqwest::Error>() {
        return match request.status() {
            Some(reqwest::StatusCode::NOT_FOUND) => tr("还没有发布可以下载的版本", "No version has been published yet").into(),
            Some(status) => {
                let text = tr("更新服务器出错，请稍后再试", "The update server has a problem; try again later");
                format!("{text} ({})", status.as_u16())
            }
            None => tr("连不上更新服务器，请检查网络后重试", "Cannot reach the update server; check the network and try again").into(),
        };
    }
    if error.is::<tokio::time::error::Elapsed>() {
        return tr("下载中断，请检查网络后重试", "The download stopped; check the network and try again").into();
    }
    if let Some(problem) = error.downcast_ref::<std::io::Error>() {
        return format!("{}{problem}", tr("保存下载的文件时出错：", "Cannot save the download: "));
    }
    tr("下载的内容没有通过校验，没有更新", "The download did not pass its checks; nothing was updated").into()
}

fn http_client(timeout: Duration) -> Result<reqwest::Client> {
    let tls = rc_relay::tls::ca()
        .client_config(iroh_relay::tls::default_provider())
        .context("TLS setup")?;
    reqwest::Client::builder()
        .tls_backend_preconfigured(tls)
        .user_agent(format!("desklink/{APP_VERSION}"))
        .connect_timeout(Duration::from_secs(8))
        .timeout(timeout)
        .build()
        .context("HTTP client")
}

async fn fetch_manifest(client: &reqwest::Client, url: &str) -> Result<Manifest> {
    let resp = client.get(url).send().await?.error_for_status()?;
    let bytes = resp.bytes().await?;
    let manifest: Manifest = serde_json::from_slice(&bytes).context("parse manifest json")?;
    verify_manifest(&manifest)?;
    Ok(manifest)
}

fn select_newest_manifest(manifests: Vec<Manifest>) -> Option<Manifest> {
    manifests.into_iter().max_by(|a, b| parse_semver(&a.version).cmp(&parse_semver(&b.version)))
}

pub async fn check() -> Result<CheckResult> {
    let manifest = latest_manifest(manifest_urls()).await?;
    if is_newer(&manifest.version, APP_VERSION) {
        Ok(CheckResult::Available(manifest))
    } else {
        Ok(CheckResult::UpToDate { current: APP_VERSION.to_string() })
    }
}

pub async fn ensure_controller_current() -> Result<()> {
    let latest = latest_manifest(crate::release::manifest_urls_for("latest.json"))
        .await
        .context(crate::i18n::tr(
            "无法核对线上签名版本，未发起远程升级",
            "Cannot verify the latest signed release; remote update cancelled",
        ))?;
    check_controller_version(APP_VERSION, &latest.version)
}

pub fn check_controller_version(controller: &str, latest: &str) -> Result<()> {
    let current = parse_semver(controller).context("invalid controller version")?;
    let required = parse_semver(latest).context("invalid target version")?;
    if current < required {
        bail!(
            "{} ({controller} < {latest})",
            crate::i18n::tr("请先升级本机，再发起远程升级", "Update this computer before updating remote devices")
        );
    }
    Ok(())
}

async fn latest_manifest(urls: Vec<String>) -> Result<Manifest> {
    let client = http_client(CHECK_TIMEOUT)?;
    let mut set = tokio::task::JoinSet::new();
    for url in urls {
        let c = client.clone();
        set.spawn(async move { (url.clone(), fetch_manifest(&c, &url).await) });
    }
    let mut valid = Vec::new();
    let mut errors = Vec::new();
    let mut grace_deadline: Option<tokio::time::Instant> = None;
    loop {
        let next = match grace_deadline {
            Some(deadline) => match tokio::time::timeout_at(deadline, set.join_next()).await {
                Ok(joined) => joined,
                Err(_) => {
                    set.abort_all();
                    break;
                }
            },
            None => set.join_next().await,
        };
        let Some(joined) = next else { break };
        match joined {
            Ok((_url, Ok(manifest))) => {
                valid.push(manifest);
                if grace_deadline.is_none() {
                    grace_deadline = Some(tokio::time::Instant::now() + Duration::from_secs(3));
                }
            }
            Ok((url, Err(e))) => errors.push((url, e)),
            Err(e) => crate::log!("update: a check failed: {e}"),
        }
    }
    select_newest_manifest(valid).ok_or_else(|| explain_sources(&errors))
}

struct UpdateLock {
    _file: std::fs::File,
}

fn acquire_update_lock(state_dir: &Path) -> Result<UpdateLock> {
    std::fs::create_dir_all(state_dir).with_context(|| format!("create {}", state_dir.display()))?;
    let lock_path = state_dir.join("update.lock");
    #[cfg(windows)]
    {
        use std::os::windows::fs::OpenOptionsExt;
        match std::fs::OpenOptions::new()
            .create(true)
            .read(true)
            .write(true)
            .share_mode(0)
            .open(&lock_path)
        {
            Ok(file) => Ok(UpdateLock { _file: file }),
            Err(e) if e.raw_os_error() == Some(32) => bail!(
                "{}",
                crate::i18n::tr("已有另一个更新任务正在进行，请稍后重试", "Another update is already in progress")
            ),
            Err(e) => Err(e).with_context(|| format!("lock {}", lock_path.display())),
        }
    }
    #[cfg(not(windows))]
    {
        use std::os::fd::AsRawFd;
        let file = std::fs::OpenOptions::new()
            .create(true)
            .read(true)
            .write(true)
            .open(&lock_path)
            .with_context(|| format!("open update lock {}", lock_path.display()))?;
        if unsafe { libc::flock(file.as_raw_fd(), libc::LOCK_EX | libc::LOCK_NB) } != 0 {
            let err = io::Error::last_os_error();
            if err.kind() == io::ErrorKind::WouldBlock {
                bail!(
                    "{}",
                    crate::i18n::tr("已有另一个更新任务正在进行，请稍后重试", "Another update is already in progress")
                );
            }
            return Err(err).with_context(|| format!("lock {}", lock_path.display()));
        }
        Ok(UpdateLock { _file: file })
    }
}

pub fn with_suffix(path: &Path, suffix: &str) -> PathBuf {
    let mut s = OsString::from(path.as_os_str());
    s.push(suffix);
    PathBuf::from(s)
}

/// Whether this copy of the app can replace itself.
pub fn can_install() -> Result<()> {
    platform::can_install()
}

/// Downloads and checks the package of `manifest`, or takes the one already there.
pub async fn download_package(
    manifest: &Manifest,
    limit: Duration,
    mut on_progress: impl FnMut(u64, Option<u64>),
) -> Result<PathBuf> {
    verify_manifest(manifest)?;
    let dir = platform::package_dir()?;
    std::fs::create_dir_all(&dir).with_context(|| format!("create {}", dir.display()))?;
    let package = dir.join(platform::PACKAGE);
    if file_sha256(&package).is_ok_and(|hash| hash.eq_ignore_ascii_case(manifest.sha256.trim())) {
        return Ok(package);
    }

    let part = with_suffix(&package, ".part");
    let deadline = Instant::now() + limit;
    let mut errors = Vec::new();
    for url in manifest.urls.iter().filter(|url| is_allowed_url(url)) {
        let remaining = deadline.saturating_duration_since(Instant::now());
        if remaining < Duration::from_secs(5) {
            bail!("{}", crate::i18n::tr("下载太慢，已经停止；请换个网络再试", "The download was too slow and has stopped; try another network"));
        }
        let client = http_client(remaining)?;
        match download_one(&client, url, &part, &manifest.sha256, &mut on_progress).await {
            Ok(()) => {
                move_file_replace(&part, &package).with_context(|| format!("finalize {}", package.display()))?;
                return Ok(package);
            }
            Err(e) => {
                let _ = std::fs::remove_file(&part);
                errors.push((url.clone(), e));
            }
        }
    }

    Err(explain_sources(&errors))
}

async fn download_one(
    client: &reqwest::Client,
    url: &str,
    dest: &Path,
    expected_sha256: &str,
    on_progress: &mut impl FnMut(u64, Option<u64>),
) -> Result<()> {
    let mut resp = client.get(url).send().await?.error_for_status()?;
    let total = resp.content_length();
    let mut file = std::fs::File::create(dest).with_context(|| format!("create {}", dest.display()))?;
    let mut hasher = Sha256::new();
    let mut downloaded = 0u64;
    on_progress(0, total);

    while let Some(chunk) = tokio::time::timeout(DOWNLOAD_STALL, resp.chunk()).await.context("the download stalled")?? {
        file.write_all(&chunk)?;
        hasher.update(&chunk);
        downloaded += chunk.len() as u64;
        on_progress(downloaded, total);
    }
    file.sync_all()?;
    drop(file);

    let actual = encode_hex(&hasher.finalize());
    if !actual.eq_ignore_ascii_case(expected_sha256.trim()) {
        bail!("sha256 mismatch: expected {}, got {}", expected_sha256.trim(), actual);
    }
    Ok(())
}

/// Checks what can be checked while the app still runs, and gives the program
/// the updater runs from.
pub fn prepare(package: &Path, version: &str) -> Result<PathBuf> {
    platform::prepare(package, version)
}

/// Starts the updater. The caller ends right after: the updater waits for it.
pub fn spawn_updater(
    program: &Path,
    manifest: &Manifest,
    package: &Path,
    state_dir: &Path,
    attempt_id: &str,
) -> Result<()> {
    let mut cmd = Command::new(program);
    cmd.arg("apply-update")
        .arg("--package")
        .arg(package)
        .arg("--sha256")
        .arg(manifest.sha256.trim())
        .arg("--version")
        .arg(manifest.version.trim().trim_start_matches('v'))
        .arg("--state-dir")
        .arg(state_dir)
        .arg("--pid")
        .arg(std::process::id().to_string())
        .arg("--attempt-id")
        .arg(attempt_id);
    cmd.stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null());
    detach(&mut cmd);
    cmd.spawn().context("start the updater")?;
    Ok(())
}

/// Keeps the updater going when the program that started it is stopped.
fn detach(cmd: &mut Command) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    // launchd ends the process group of an app it started.
    #[cfg(unix)]
    {
        use std::os::unix::process::CommandExt;
        cmd.process_group(0);
    }
}

#[cfg(not(windows))]
fn wait_pid_exit(pid: u32, timeout_ms: u32) -> Result<()> {
    if pid == 0 {
        return Ok(());
    }
    let deadline = Instant::now() + Duration::from_millis(timeout_ms as u64);
    while unsafe { libc::kill(pid as i32, 0) } == 0 && Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(50));
    }
    if unsafe { libc::kill(pid as i32, 0) } == 0 {
        bail!("old updater process {pid} did not exit");
    }
    Ok(())
}

#[cfg(windows)]
fn wait_pid_exit(pid: u32, timeout_ms: u32) -> Result<()> {
    use windows::Win32::{
        Foundation::{CloseHandle, ERROR_INVALID_PARAMETER, WAIT_OBJECT_0},
        System::Threading::{OpenProcess, PROCESS_SYNCHRONIZE, WaitForSingleObject},
    };
    if pid != 0 {
        unsafe {
            let h = match OpenProcess(PROCESS_SYNCHRONIZE, false, pid) {
                Ok(h) => h,
                Err(e) if e.code() == ERROR_INVALID_PARAMETER.to_hresult() => return Ok(()),
                Err(e) => return Err(e.into()),
            };
            let result = WaitForSingleObject(h, timeout_ms);
            let _ = CloseHandle(h);
            if result != WAIT_OBJECT_0 {
                bail!("old updater process {pid} did not exit");
            }
        }
    }
    Ok(())
}

fn now_unix() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0)
}

/// How the update that ended a moment ago went, for the window to say it once.
pub fn recent_outcome(state_dir: &Path) -> Option<Progress> {
    let result = read_update_result(state_dir)?;
    if now_unix().saturating_sub(result.ts_unix) > RECENT_OUTCOME.as_secs() {
        return None;
    }
    let is_current = result.target_version == APP_VERSION;
    let phase = match result.status.as_str() {
        "ok" if is_current => Phase::Installed,
        "rolled_back" if !is_current => Phase::Restored,
        "failed" if !is_current => Phase::Failed,
        _ => return None,
    };
    Some(Progress { phase, version: result.target_version, problem: result.error, ..Progress::default() })
}

pub fn read_update_result(dir: &Path) -> Option<UpdateResult> {
    let text = std::fs::read_to_string(dir.join("update-result.json")).ok()?;
    serde_json::from_str(&text).ok()
}

fn write_json_atomic<T: Serialize>(path: &Path, value: &T) -> Result<()> {
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent).with_context(|| format!("create {}", parent.display()))?;
    }
    let tmp = with_suffix(path, ".tmp");
    let mut f = std::fs::File::create(&tmp).with_context(|| format!("create {}", tmp.display()))?;
    serde_json::to_writer(&mut f, value)?;
    f.sync_all()?;
    drop(f);
    move_file_replace(&tmp, path).with_context(|| format!("commit {}", path.display()))?;
    Ok(())
}

fn write_update_result(
    dir: &Path,
    target_version: &str,
    attempt_id: Option<&str>,
    status: &str,
    error: &str,
) -> Result<()> {
    let res = UpdateResult {
        target_version: target_version.trim().trim_start_matches('v').to_string(),
        status: status.to_string(),
        attempt_id: attempt_id.map(str::to_owned),
        error: error.replace(['\r', '\n', '\t'], " ").trim().to_string(),
        ts_unix: now_unix(),
    };
    write_json_atomic(&dir.join("update-result.json"), &res)
}

fn file_sha256(path: &Path) -> io::Result<String> {
    let mut sum = Sha256::new();
    let mut f = std::fs::File::open(path)?;
    let mut buf = [0u8; 32 * 1024];
    loop {
        let n = f.read(&mut buf)?;
        if n == 0 {
            break;
        }
        sum.update(&buf[..n]);
    }
    Ok(encode_hex(&sum.finalize()))
}

#[cfg(windows)]
fn move_file_replace(from: &Path, to: &Path) -> io::Result<()> {
    use windows::{
        Win32::Storage::FileSystem::{MOVEFILE_REPLACE_EXISTING, MoveFileExW},
        core::HSTRING,
    };
    unsafe {
        MoveFileExW(&HSTRING::from(from.as_os_str()), &HSTRING::from(to.as_os_str()), MOVEFILE_REPLACE_EXISTING)
            .map_err(|e| io::Error::from_raw_os_error(e.code().0 & 0xffff))
    }
}

#[cfg(not(windows))]
fn move_file_replace(from: &Path, to: &Path) -> io::Result<()> {
    std::fs::rename(from, to)
}

fn parse_pipe_version(reply: &str) -> Option<String> {
    // The window's pipe answers `ok<tab>` in front of the version, the node's `ok` on its own line.
    let ver = reply.strip_prefix("ok")?.trim().trim_start_matches('v');
    (!ver.is_empty()).then(|| ver.to_string())
}

/// Waits until the node of `version` answers.
fn wait_until_ready(version: &str) -> Result<()> {
    let deadline = Instant::now() + READY_TIMEOUT;
    let mut last_err = String::from("no answer");
    while Instant::now() < deadline {
        match crate::node::call_here("version") {
            Ok(reply) => match parse_pipe_version(&reply) {
                Some(running) if running == version => return Ok(()),
                Some(running) => last_err = format!("version {running} is running"),
                None => last_err = format!("unexpected answer: {}", reply.trim()),
            },
            Err(e) => last_err = format!("{e:#}"),
        }
        std::thread::sleep(Duration::from_millis(250));
    }
    bail!("version {version} did not come up: {last_err}")
}

/// The updater: replaces the app with the package, or leaves the old version running.
pub fn apply_update(args: ApplyUpdateArgs) -> Result<()> {
    std::fs::create_dir_all(&args.state_dir)?;
    let _ = crate::service::redirect_to(&args.state_dir.join("update.log"));
    let _lock = acquire_update_lock_with_retry(&args.state_dir, Duration::from_secs(3))?;
    crate::log!("update: {APP_VERSION} to {}", args.version);
    let installed = wait_pid_exit(args.pid, 15_000).and_then(|()| install(&args));
    let (status, error) = match &installed {
        Ok(()) => ("ok", String::new()),
        Err(e) => {
            crate::log!("update: {e:#}; going back to {APP_VERSION}");
            match platform::restore(APP_VERSION) {
                Ok(()) => ("rolled_back", format!("{e:#}")),
                Err(restore) => ("failed", format!("{e:#}; going back failed: {restore:#}")),
            }
        }
    };
    crate::log!("update: {status} {error}");
    let written = write_update_result(&args.state_dir, &args.version, args.attempt_id.as_deref(), status, &error);
    platform::finish(installed.is_ok());
    let _ = std::fs::remove_file(&args.package);
    installed.and(written)
}

fn install(args: &ApplyUpdateArgs) -> Result<()> {
    let hash = file_sha256(&args.package).with_context(|| format!("read {}", args.package.display()))?;
    if !hash.eq_ignore_ascii_case(&args.sha256) {
        bail!("the package changed after the download");
    }
    platform::install(&args.package, &args.version)
}

fn acquire_update_lock_with_retry(state_dir: &Path, timeout: Duration) -> Result<UpdateLock> {
    let deadline = Instant::now() + timeout;
    loop {
        match acquire_update_lock(state_dir) {
            Err(_) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(150)),
            result => return result,
        }
    }
}

/// Removes what an update left behind, once its updater has ended.
pub fn schedule_stale_cleanup() {
    let _ = std::thread::Builder::new().name("rc-update-cleanup".into()).spawn(|| {
        for _ in 0..10 {
            std::thread::sleep(Duration::from_secs(30));
            let state_dir = crate::install::service_data_dir().unwrap_or_else(crate::service::data_dir);
            if let Ok(_lock) = acquire_update_lock(&state_dir) {
                platform::clean_up();
                return;
            }
        }
    });
}

pub fn run_cli(args: UpdateArgs) -> Result<()> {
    let rt = tokio::runtime::Builder::new_current_thread().enable_all().build()?;
    println!("Current version: v{APP_VERSION}");
    println!("Checking for updates...");
    let manifest = match rt.block_on(check())? {
        CheckResult::UpToDate { current } => {
            println!("Already up to date (v{current}).");
            return Ok(());
        }
        CheckResult::Available(manifest) => manifest,
    };
    let next = manifest.version.trim().trim_start_matches('v').to_string();
    println!("New version available: v{next}");
    if !manifest.notes.trim().is_empty() {
        println!("{}", manifest.notes.trim());
    }
    if args.check {
        return Ok(());
    }
    if !args.yes {
        print!("Download and install v{next}? [y/N]: ");
        io::stdout().flush()?;
        let mut line = String::new();
        io::stdin().read_line(&mut line)?;
        if !matches!(line.trim().to_ascii_lowercase().as_str(), "y" | "yes") {
            println!("Cancelled.");
            return Ok(());
        }
    }

    // The running DeskLink has the rights and the sessions to end.
    let reply = crate::node::call_here_with_wait("update-start", Duration::from_secs(5))
        .context("DeskLink is not running; open it and try again")?;
    match reply.split_once('\t') {
        Some(("err", why)) => bail!("{}", why.trim()),
        _ => println!("Updating. DeskLink restarts by itself; see update.log in its data directory."),
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn remote_update_requires_controller_at_least_as_new_as_target() {
        assert!(check_controller_version("1.2.9", "v1.2.10").is_err());
        assert!(check_controller_version("1.2.10-rc", "v1.2.10").is_err());
        assert!(check_controller_version("", "1.2.10").is_err());
        assert!(check_controller_version("1.2.10", "bad").is_err());
        assert!(check_controller_version("1.2.10", "v1.2.10").is_ok());
        assert!(check_controller_version("1.3.0", "v1.2.10").is_ok());
    }

    #[test]
    fn semver_ordering() {
        assert!(is_newer("0.3.1", "0.3.0"));
        assert!(is_newer("v1.0.0", "0.9.9"));
        assert!(is_newer("0.3.1", "0.3.1-rc1"));
        assert!(!is_newer("0.3.0", "0.3.0"));
        assert!(!is_newer("0.2.9", "0.3.0"));
        assert!(!is_newer("0.3.1-rc1", "0.3.1"));
    }

    #[test]
    fn verifies_node_ed25519_signature() {
        let m = Manifest {
            version: "0.3.1".into(),
            sha256: "0".repeat(64),
            notes: "test".into(),
            urls: vec!["https://github.com/CharlesHYF/desk-link/releases/download/v0.3.1/desklink.exe".into()],
            sig: "99b70f0c5a0057165b15c978a79e772fb514a572ff32bd127632ef3e3eaddc1e01328f4c2ee28aca0bfb734697949d7e5d5c015903d4e402e1d72eb06fdddc04".into(),
        };
        verify_manifest_with_key(&m, UPDATE_PUBLIC_KEY_HEX).expect("valid signature");

        let mut bad = m.clone();
        bad.version = "0.3.2".into();
        assert!(verify_manifest_with_key(&bad, UPDATE_PUBLIC_KEY_HEX).is_err());

        let mut http_only = m.clone();
        http_only.urls = vec!["http://example.com/rc.exe".into()];
        assert!(verify_manifest_with_key(&http_only, UPDATE_PUBLIC_KEY_HEX).is_err());
    }

    #[test]
    fn select_newest_manifest_prefers_higher_semver() {
        let mk = |v: &str| Manifest {
            version: v.into(),
            sha256: "0".repeat(64),
            notes: String::new(),
            urls: vec!["https://example.com/rc.exe".into()],
            sig: "0".repeat(128),
        };
        let picked = select_newest_manifest(vec![mk("1.2.10"), mk("1.2.12"), mk("1.2.11")]).unwrap();
        assert_eq!(picked.version, "1.2.12");
    }

    #[test]
    fn exclusive_lock_file_blocks_second_holder_until_drop() {
        let dir = std::env::temp_dir().join(format!("rc-update-lock-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        let lock1 = acquire_update_lock(&dir).expect("first lock");
        assert!(acquire_update_lock(&dir).is_err());
        assert!(dir.join("update.lock").is_file());
        drop(lock1);
        let _lock2 = acquire_update_lock(&dir).expect("lock after release");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn progress_survives_the_snapshot_line() {
        for (phase, _) in Phase::ALL {
            let progress =
                Progress { phase, version: "1.4.0".into(), done: 5, total: 9, problem: "exit\tcode\n7".into() };
            let line = progress.line();
            let fields: Vec<&str> = line.split('\t').collect();
            assert_eq!(Progress::parse(&fields), Progress { problem: "exit code 7".into(), ..progress });
        }
        assert_eq!(Progress::parse(&[]), Progress::default());
    }

    #[test]
    fn the_window_hears_of_an_update_only_while_it_is_recent() {
        let dir = std::env::temp_dir().join(format!("rc-update-outcome-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        assert_eq!(recent_outcome(&dir), None);
        write_update_result(&dir, APP_VERSION, None, "ok", "").unwrap();
        assert_eq!(recent_outcome(&dir).unwrap().phase, Phase::Installed);
        write_update_result(&dir, "99.0.0", None, "rolled_back", "no answer").unwrap();
        let outcome = recent_outcome(&dir).unwrap();
        assert_eq!((outcome.phase, outcome.version.as_str(), outcome.problem.as_str()), (Phase::Restored, "99.0.0", "no answer"));
        // A later version came some other way: the old failure says nothing any more.
        write_update_result(&dir, APP_VERSION, None, "rolled_back", "").unwrap();
        assert_eq!(recent_outcome(&dir), None);
        let old = UpdateResult { ts_unix: now_unix() - 600, ..read_update_result(&dir).unwrap() };
        write_json_atomic(&dir.join("update-result.json"), &UpdateResult { status: "ok".into(), ..old }).unwrap();
        assert_eq!(recent_outcome(&dir), None);
        let _ = std::fs::remove_dir_all(&dir);
    }

    /// Answers every request with `body`, on a port of its own.
    async fn serve(body: &'static [u8]) -> String {
        serve_status("200 OK", body).await
    }

    async fn serve_status(status: &'static str, body: &'static [u8]) -> String {
        use tokio::io::{AsyncReadExt as _, AsyncWriteExt as _};
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let url = format!("http://{}/package", listener.local_addr().unwrap());
        tokio::spawn(async move {
            while let Ok((mut stream, _)) = listener.accept().await {
                let mut request = [0u8; 1024];
                let _ = stream.read(&mut request).await;
                let head = format!("HTTP/1.1 {status}\r\nContent-Length: {}\r\nConnection: close\r\n\r\n", body.len());
                let _ = stream.write_all(head.as_bytes()).await;
                let _ = stream.write_all(body).await;
            }
        });
        url
    }

    /// The text for the person updating never holds an address or a library's error.
    #[tokio::test]
    async fn a_failed_check_says_what_to_do() {
        let gone = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap().local_addr().unwrap();
        for (url, wanted) in [
            (serve_status("404 Not Found", b"").await, ["还没有发布", "has been published"]),
            (serve_status("503 Service Unavailable", b"").await, ["出错，请稍后再试 (503)", "try again later (503)"]),
            (serve(b"{}").await, ["没有通过校验", "did not pass its checks"]),
            (format!("http://{gone}/latest.json"), ["连不上更新服务器", "Cannot reach the update server"]),
        ] {
            let text = format!("{:#}", latest_manifest(vec![url]).await.unwrap_err());
            assert!(wanted.iter().any(|part| text.contains(part)) && !text.contains("http"), "{text}");
        }
    }

    #[tokio::test]
    async fn a_damaged_package_is_refused() {
        let dir = std::env::temp_dir().join(format!("rc-update-damaged-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let url = serve(b"package").await;
        let tls = rc_relay::tls::ca().client_config(iroh_relay::tls::default_provider()).unwrap();
        let client = reqwest::Client::builder().tls_backend_preconfigured(tls).no_proxy().build().unwrap();
        let good = encode_hex(&Sha256::digest(b"package"));
        let file = dir.join("package");
        let mut seen = Vec::new();
        download_one(&client, &url, &file, &good, &mut |done, total| seen.push((done, total))).await.unwrap();
        assert_eq!(std::fs::read(&file).unwrap(), b"package");
        assert_eq!(seen.last(), Some(&(7, Some(7))));
        let other = encode_hex(&Sha256::digest(b"another package"));
        let refused = download_one(&client, &url, &file, &other, &mut |_, _| {}).await;
        assert!(refused.unwrap_err().to_string().contains("sha256 mismatch"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn parses_the_version_the_node_answers() {
        assert_eq!(parse_pipe_version("ok\n1.2.12\n"), Some("1.2.12".into()));
        assert_eq!(parse_pipe_version("ok\t1.2.12\n"), Some("1.2.12".into()));
        assert_eq!(parse_pipe_version("ok\n"), None);
        assert_eq!(parse_pipe_version("err\tboom\n"), None);
    }

    #[test]
    fn update_result_round_trip_creates_missing_dir() {
        let dir = std::env::temp_dir().join(format!("rc-update-res-{}", std::process::id())).join("nested");
        let _ = std::fs::remove_dir_all(dir.parent().unwrap());
        write_update_result(&dir, "v1.2.13", Some("retry-2"), "rolled_back", "service failed\nline2").unwrap();
        let got = read_update_result(&dir).expect("read result");
        assert_eq!(got.target_version, "1.2.13");
        assert_eq!(got.status, "rolled_back");
        assert_eq!(got.attempt_id.as_deref(), Some("retry-2"));
        assert_eq!(got.error, "service failed line2");
        let _ = std::fs::remove_dir_all(dir.parent().unwrap());
    }
}
