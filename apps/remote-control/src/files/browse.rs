/*!
 * 浏览文件夹和按路径读取文件，文件传输窗口的本机一栏和对方的请求都用它
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use super::*;

/// 一次最多列出的数量和层数，防止选中整个磁盘。
pub(super) const MAX_ENTRIES: usize = 100_000;
const MAX_DEPTH: usize = 64;

/// 一个文件夹的内容。
#[derive(Clone, Debug, Default)]
pub(crate) struct Listing {
    pub items: Vec<Entry>,
    /// 因为是链接、特殊文件或名称不支持而略过的数量
    pub skipped: u32,
}

/// 列出一层，不含隐藏文件。
#[cfg(any(feature = "desktop", test))]
pub(crate) fn list(path: &str) -> Result<Listing> {
    read_folder(Path::new(path), false)
}

/// 只读取每一项的属性，不打开它，Mac 不会因此询问 "桌面" 等文件夹的权限。
fn read_folder(path: &Path, with_hidden: bool) -> Result<Listing> {
    let folder = Dir::open(path, false)?;
    let mut listing = Listing::default();
    for item in std::fs::read_dir(&folder.path)? {
        let item = item?;
        let Ok(meta) = platform::entry_metadata(&item) else {
            listing.skipped += 1;
            continue;
        };
        let name = item.file_name().into_string().unwrap_or_default();
        if !with_hidden && is_hidden(&name, &meta) {
            continue;
        }
        if !is_transferable(&meta) || platform::validate(&name).is_err() {
            listing.skipped += 1;
            continue;
        }
        let kind = if meta.is_dir() { EntryKind::Directory } else { EntryKind::File };
        let len = if meta.is_dir() { 0 } else { meta.len() };
        listing.items.push(Entry { name, kind, len, modified_ms: platform::modified(&meta).unwrap_or(0) });
    }
    Ok(listing)
}

#[cfg(windows)]
fn is_hidden(_name: &str, meta: &std::fs::Metadata) -> bool {
    use std::os::windows::fs::MetadataExt;
    use windows::Win32::Storage::FileSystem::{FILE_ATTRIBUTE_HIDDEN, FILE_ATTRIBUTE_SYSTEM};
    meta.file_attributes() & (FILE_ATTRIBUTE_HIDDEN.0 | FILE_ATTRIBUTE_SYSTEM.0) != 0
}

#[cfg(target_os = "macos")]
fn is_hidden(name: &str, meta: &std::fs::Metadata) -> bool {
    use std::os::macos::fs::MetadataExt;
    name.starts_with('.') || meta.st_flags() & libc::UF_HIDDEN != 0
}

#[cfg(not(any(windows, target_os = "macos")))]
fn is_hidden(name: &str, _meta: &std::fs::Metadata) -> bool {
    name.starts_with('.')
}

/// 普通的文件夹和文件，不包括各种链接。
#[cfg(windows)]
fn is_transferable(meta: &std::fs::Metadata) -> bool {
    use std::os::windows::fs::MetadataExt;
    use windows::Win32::Storage::FileSystem::FILE_ATTRIBUTE_REPARSE_POINT;
    (meta.is_dir() || meta.is_file()) && meta.file_attributes() & FILE_ATTRIBUTE_REPARSE_POINT.0 == 0
}

#[cfg(unix)]
fn is_transferable(meta: &std::fs::Metadata) -> bool {
    use std::os::unix::fs::MetadataExt;
    meta.is_dir() || meta.is_file() && meta.nlink() == 1
}

/// 回复 `List`，内容多时分成几次发送。
pub(super) async fn send_listing(out: &mut SendStream, home: &Path, path: &str, recursive: bool) -> Result<()> {
    if path.is_empty() {
        return reply(out, Reply::Places(places::list(home))).await;
    }
    let root = Path::new(path);
    let mut folders = vec![String::new()];
    let (mut batch, mut batch_size) = (Vec::new(), 0);
    let (mut count, mut skipped) = (0, 0);
    while let Some(base) = folders.pop() {
        let listing = match read_folder(&platform::resolve(root, &base)?, recursive) {
            Ok(listing) => listing,
            Err(_) if !base.is_empty() => {
                skipped += 1;
                continue;
            }
            Err(e) => return Err(e),
        };
        skipped += listing.skipped;
        count += listing.items.len();
        ensure!(count <= MAX_ENTRIES && base.matches('/').count() < MAX_DEPTH, "folder too large or deeply nested");
        for mut item in listing.items {
            if !base.is_empty() {
                item.name = format!("{base}/{}", item.name);
            }
            if recursive && item.kind == EntryKind::Directory {
                folders.push(item.name.clone());
            }
            batch_size += item.name.len();
            batch.push(item);
            if batch_size >= ENTRIES_BATCH || batch.len() >= ENTRIES_BATCH / 64 {
                batch_size = 0;
                reply(out, Reply::Entries { items: std::mem::take(&mut batch), skipped, more: true }).await?;
            }
        }
    }
    reply(out, Reply::Entries { items: batch, skipped, more: false }).await
}

/// 回复 `Fetch`，续传时文件变了就回复 412。
pub(super) async fn send_requested(
    out: &mut SendStream,
    path: &str,
    offset: u64,
    len: u64,
    modified_ms: i64,
) -> Result<()> {
    let (mut file, stamp) = match Dir::source(Path::new(path)) {
        Ok(source) => source,
        Err(e) => {
            let is_missing =
                e.downcast_ref::<std::io::Error>().is_some_and(|e| e.kind() == std::io::ErrorKind::NotFound);
            let code = if is_missing { 404 } else { 403 };
            return reply(out, Reply::Error { code, message: e.to_string() }).await;
        }
    };
    let now_ms = platform::modified(&file.metadata()?).unwrap_or(0);
    if offset > stamp.len || offset > 0 && (stamp.len, now_ms) != (len, modified_ms) {
        return reply(out, Reply::Error { code: 412, message: "source changed".into() }).await;
    }
    reply(out, Reply::Ready { len: stamp.len, modified_ms: now_ms, resume_offset: offset }).await?;
    send_file(out, &mut file, &stamp, offset, |_| {}).await
}

/// 对方系统用的路径分隔符。
#[cfg(any(feature = "desktop", test))]
fn separator(path: &str) -> char {
    if path.starts_with('/') { '/' } else { '\\' }
}

/// 在对方的路径后面接上一段用 `/` 分隔的相对路径。
#[cfg(any(feature = "desktop", test))]
pub(crate) fn join(base: &str, relative: &str) -> String {
    let mark = separator(base);
    let relative = relative.replace('/', &mark.to_string());
    if base.ends_with(mark) { format!("{base}{relative}") } else { format!("{base}{mark}{relative}") }
}

/// 上一级文件夹，已经在磁盘最上层时没有。
#[cfg(any(feature = "desktop", test))]
pub(crate) fn parent(path: &str) -> Option<String> {
    let mark = separator(path);
    let (above, name) = path.trim_end_matches(mark).rsplit_once(mark)?;
    if name.is_empty() {
        return None;
    }
    // 磁盘最上层的写法是 "/" 和 "C:\"，末尾有分隔符
    let is_top = !above.contains(mark);
    Some(if is_top { format!("{above}{mark}") } else { above.to_owned() })
}

/// 用户输入的是不是完整路径，两种系统的写法都接受。
#[cfg(any(feature = "desktop", test))]
pub(crate) fn is_full(path: &str) -> bool {
    path.starts_with('/') || path.starts_with(r"\\") || path.get(1..3) == Some(r":\")
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;

    #[test]
    fn paths_follow_the_other_computers_style() {
        assert_eq!(join(r"C:\", "a/b.txt"), r"C:\a\b.txt");
        assert_eq!(join(r"C:\Users\me", "a"), r"C:\Users\me\a");
        assert_eq!(join("/", "a"), "/a");
        assert_eq!(join("/Users/me", "a/b"), "/Users/me/a/b");
        for (path, above) in [
            (r"C:\Users\me", Some(r"C:\Users")),
            (r"C:\Users", Some(r"C:\")),
            (r"C:\", None),
            ("/Users/me", Some("/Users")),
            ("/Users", Some("/")),
            ("/", None),
        ] {
            assert_eq!(parent(path).as_deref(), above, "{path}");
        }
        for (path, expected) in [("/a", true), (r"D:\", true), (r"\\nas\a", true), ("文件", false), ("D:", false)] {
            assert_eq!(is_full(path), expected, "{path}");
        }
    }

    #[test]
    fn a_folder_lists_plain_items_and_counts_what_it_leaves_out() -> Result<()> {
        let root = std::env::temp_dir().join(format!("rc-browse-{:032x}", nonce()?));
        fs::create_dir(&root)?;
        #[cfg(unix)]
        let root = root.canonicalize()?;
        fs::create_dir(root.join("folder"))?;
        fs::write(root.join("a.txt"), b"abc")?;
        fs::write(root.join("part.rcpart"), b"x")?;
        #[cfg(unix)]
        {
            fs::write(root.join(".hidden"), b"x")?;
            std::os::unix::fs::symlink(root.join("a.txt"), root.join("link"))?;
        }
        let mut listing = list(root.to_str().context("path")?)?;
        listing.items.sort_by(|a, b| a.name.cmp(&b.name));
        let shown: Vec<_> = listing.items.iter().map(|item| (item.name.as_str(), item.kind, item.len)).collect();
        assert_eq!(shown, [("a.txt", EntryKind::File, 3), ("folder", EntryKind::Directory, 0)]);
        assert_eq!(listing.skipped, if cfg!(unix) { 2 } else { 1 });
        for path in ["relative", "", "../x"] {
            assert!(list(path).is_err(), "{path}");
        }
        fs::remove_dir_all(root)?;
        Ok(())
    }
}
