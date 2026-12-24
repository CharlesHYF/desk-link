//! Framing for the independent file stream. Filesystem resolution and permission checks belong to the host.
use anyhow::{Result, ensure};
use bytes::{Buf, BufMut, Bytes, BytesMut};

pub const FILES_ALPN: &[u8] = b"rc/files/1";
pub const MAX_FRAME: usize = 1024 * 1024;
pub const MAX_CHUNK: usize = 64 * 1024;
pub const MAX_TEXT: usize = 64 * 1024;
pub const MAX_PATH: usize = 4096;
pub const MAX_OFFERS: usize = 128;
/// One `Entries` reply is sent once its names reach this many bytes.
pub const ENTRIES_BATCH: usize = 128 * 1024;

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
#[repr(u8)]
pub enum Kind {
    Pending = 1,
    Ack = 2,
    Decline = 3,
    PutInit = 4,
    GetInit = 5,
    Cancel = 6,
    Data = 7,
    Finish = 8,
    Reply = 9,
    Error = 10,
    PutText = 11,
    List = 12,
    Fetch = 13,
    PutInto = 14,
}

impl TryFrom<u8> for Kind {
    type Error = anyhow::Error;

    fn try_from(value: u8) -> Result<Self> {
        Ok(match value {
            1 => Self::Pending,
            2 => Self::Ack,
            3 => Self::Decline,
            4 => Self::PutInit,
            5 => Self::GetInit,
            6 => Self::Cancel,
            7 => Self::Data,
            8 => Self::Finish,
            9 => Self::Reply,
            10 => Self::Error,
            11 => Self::PutText,
            12 => Self::List,
            13 => Self::Fetch,
            14 => Self::PutInto,
            _ => anyhow::bail!("unknown file frame kind {value}"),
        })
    }
}

#[derive(Debug, Eq, PartialEq)]
pub struct Frame {
    pub kind: Kind,
    pub payload: Bytes,
}

impl Frame {
    pub fn encode(self) -> Result<Bytes> {
        let n = self.payload.len();
        ensure!(n <= payload_limit(self.kind), "file frame too large");
        let mut out = BytesMut::with_capacity(5 + n);
        out.put_u32((1 + n) as u32);
        out.put_u8(self.kind as u8);
        out.extend_from_slice(&self.payload);
        Ok(out.freeze())
    }

    /// Leaves incomplete data untouched. Rejects oversized lengths before allocating a body.
    pub fn decode(input: &mut BytesMut) -> Result<Option<Self>> {
        if input.len() < 4 {
            return Ok(None);
        }
        let n = (&input[..4]).get_u32() as usize;
        ensure!((1..=MAX_FRAME).contains(&n), "invalid file frame length");
        let Some(&tag) = input.get(4) else {
            return Ok(None);
        };
        let kind = Kind::try_from(tag)?;
        ensure!(n - 1 <= payload_limit(kind), "file frame too large");
        if input.len() < 4 + n {
            return Ok(None);
        }
        input.advance(5);
        Ok(Some(Self { kind, payload: input.split_to(n - 1).freeze() }))
    }
}

fn payload_limit(kind: Kind) -> usize {
    match kind {
        Kind::Data => MAX_CHUNK,
        Kind::PutText => 16 + MAX_TEXT,
        _ => MAX_FRAME - 1,
    }
}

/// Upload paths are relative to the receiver's configured download directory.
pub fn path_parts(path: &str) -> Result<impl Iterator<Item = &str>> {
    ensure!(path.len() <= MAX_PATH, "file path too long");
    let parts = path.split('/').filter(move |_| !path.is_empty());
    for part in parts.clone() {
        ensure!(
            !part.is_empty()
                && part != "."
                && part != ".."
                && !part.contains(['\\', ':', '\0']),
            "invalid file path component"
        );
    }
    Ok(parts)
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
#[repr(u8)]
pub enum EntryKind { File = 0, Directory = 1, Text = 2 }

impl EntryKind {
    fn read(p: &mut Bytes) -> Result<Self> {
        Ok(match p.try_get_u8()? {
            0 => Self::File,
            1 => Self::Directory,
            2 => Self::Text,
            _ => anyhow::bail!("invalid entry kind"),
        })
    }

    fn check_file(self, len: u64) -> Result<()> {
        ensure!(self != Self::Text, "text requires PutText");
        ensure!(self != Self::Directory || len == 0, "directory cannot have file bytes");
        Ok(())
    }
}

pub fn validate_text(text: &str) -> Result<()> {
    ensure!(!text.is_empty() && !text.contains('\0'), "invalid text");
    ensure!(text.len() <= MAX_TEXT, "text exceeds 64 KiB");
    Ok(())
}

fn read_body(p: &mut Bytes) -> Result<String> {
    let text = std::str::from_utf8(p)?;
    validate_text(text)?;
    let body = text.to_owned();
    p.clear();
    Ok(body)
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct FilePath {
    pub relative: String,
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum Request {
    Pending,
    Ack { id: u128 },
    Decline { id: u128 },
    PutInit { id: u128, file: FilePath, len: u64, modified_ms: i64, kind: EntryKind },
    PutText { id: u128, text: String },
    GetInit { id: u128, offset: u64 },
    Cancel { id: u128 },
    /// Browsing connections only, as the next two. An empty path asks for the usual places.
    List { path: String, recursive: bool },
    /// `len` and `modified_ms` as seen before: checked when resuming (`offset` > 0).
    Fetch { path: String, offset: u64, len: u64, modified_ms: i64 },
    /// `PutInit` into a folder of the sender's choice.
    PutInto { dir: String, id: u128, file: FilePath, len: u64, modified_ms: i64, kind: EntryKind },
}

impl Request {
    pub fn encode(&self) -> Result<Frame> {
        let mut out = BytesMut::new();
        let kind = match self {
            Self::Pending => Kind::Pending,
            Self::Ack { id } => { out.put_u128(*id); Kind::Ack }
            Self::Decline { id } => { out.put_u128(*id); Kind::Decline }
            Self::PutText { id, text } => {
                validate_text(text)?;
                out.put_u128(*id);
                out.extend_from_slice(text.as_bytes());
                Kind::PutText
            }
            Self::PutInit { id, file, len, modified_ms, kind } => {
                kind.check_file(*len)?;
                out.put_u128(*id);
                put_path(&mut out, file)?;
                out.put_u64(*len);
                out.put_i64(*modified_ms);
                out.put_u8(*kind as u8);
                Kind::PutInit
            }
            Self::GetInit { id, offset } => {
                out.put_u128(*id);
                out.put_u64(*offset);
                Kind::GetInit
            }
            Self::Cancel { id } => {
                out.put_u128(*id);
                Kind::Cancel
            }
            Self::List { path, recursive } => {
                put_native_path(&mut out, path)?;
                out.put_u8(u8::from(*recursive));
                Kind::List
            }
            Self::Fetch { path, offset, len, modified_ms } => {
                put_native_path(&mut out, path)?;
                out.put_u64(*offset);
                out.put_u64(*len);
                out.put_i64(*modified_ms);
                Kind::Fetch
            }
            Self::PutInto { dir, id, file, len, modified_ms, kind } => {
                kind.check_file(*len)?;
                put_native_path(&mut out, dir)?;
                out.put_u128(*id);
                put_path(&mut out, file)?;
                out.put_u64(*len);
                out.put_i64(*modified_ms);
                out.put_u8(*kind as u8);
                Kind::PutInto
            }
        };
        Ok(Frame { kind, payload: out.freeze() })
    }

    pub fn decode(frame: Frame) -> Result<Self> {
        let mut p = frame.payload;
        let request = match frame.kind {
            Kind::Pending => Self::Pending,
            Kind::Ack => Self::Ack { id: p.try_get_u128()? },
            Kind::Decline => Self::Decline { id: p.try_get_u128()? },
            Kind::PutInit => Self::PutInit {
                id: p.try_get_u128()?,
                file: get_path(&mut p)?,
                len: p.try_get_u64()?,
                modified_ms: p.try_get_i64()?,
                kind: EntryKind::read(&mut p)?,
            },
            Kind::PutText => Self::PutText { id: p.try_get_u128()?, text: read_body(&mut p)? },
            Kind::GetInit => Self::GetInit {
                id: p.try_get_u128()?,
                offset: p.try_get_u64()?,
            },
            Kind::Cancel => Self::Cancel { id: p.try_get_u128()? },
            Kind::List => Self::List { path: get_native_path(&mut p)?, recursive: p.try_get_u8()? == 1 },
            Kind::Fetch => Self::Fetch {
                path: get_native_path(&mut p)?,
                offset: p.try_get_u64()?,
                len: p.try_get_u64()?,
                modified_ms: p.try_get_i64()?,
            },
            Kind::PutInto => Self::PutInto {
                dir: get_native_path(&mut p)?,
                id: p.try_get_u128()?,
                file: get_path(&mut p)?,
                len: p.try_get_u64()?,
                modified_ms: p.try_get_i64()?,
                kind: EntryKind::read(&mut p)?,
            },
            kind => anyhow::bail!("unexpected file request kind {kind:?}"),
        };
        if let Self::PutInit { kind, len, .. } | Self::PutInto { kind, len, .. } = request { kind.check_file(len)?; }
        ensure!(!p.has_remaining(), "trailing bytes in file request");
        Ok(request)
    }
}

fn put_path(out: &mut BytesMut, value: &FilePath) -> Result<()> {
    let _ = path_parts(&value.relative)?;
    put_text(out, &value.relative)
}

fn get_path(input: &mut Bytes) -> Result<FilePath> {
    let relative = get_text(input)?;
    let _ = path_parts(&relative)?;
    Ok(FilePath { relative })
}

/// A path as the browsed computer writes it: only that computer can check it.
fn put_native_path(out: &mut BytesMut, path: &str) -> Result<()> {
    ensure!(!path.contains('\0'), "invalid path");
    put_text(out, path)
}

fn get_native_path(input: &mut Bytes) -> Result<String> {
    let path = get_text(input)?;
    ensure!(!path.contains('\0'), "invalid path");
    Ok(path)
}

fn put_text(out: &mut BytesMut, text: &str) -> Result<()> {
    ensure!(text.len() <= MAX_PATH, "file field too long");
    out.put_u16(text.len() as u16);
    out.extend_from_slice(text.as_bytes());
    Ok(())
}

fn get_text(input: &mut Bytes) -> Result<String> {
    let n = input.try_get_u16()? as usize;
    ensure!(n <= input.remaining() && n <= MAX_PATH, "invalid file field length");
    Ok(String::from_utf8(input.split_to(n).to_vec())?)
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Offer {
    pub id: u128,
    pub kind: EntryKind,
    pub name: String,
    pub len: u64,
    pub modified_ms: i64,
}

/// One line of a listed folder. `name` is relative to it ("sub/a.txt" in a
/// recursive list).
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Entry {
    pub name: String,
    pub kind: EntryKind,
    pub len: u64,
    pub modified_ms: i64,
}

/// What a `Place` is. Its reader names and draws it.
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
#[repr(u8)]
pub enum PlaceKind { Disk = 0, Home = 1, Desktop = 2, Documents = 3, Downloads = 4, Pictures = 5, Videos = 6, Music = 7 }

impl PlaceKind {
    fn read(p: &mut Bytes) -> Result<Self> {
        Ok(match p.try_get_u8()? {
            0 => Self::Disk,
            1 => Self::Home,
            2 => Self::Desktop,
            3 => Self::Documents,
            4 => Self::Downloads,
            5 => Self::Pictures,
            6 => Self::Videos,
            7 => Self::Music,
            kind => anyhow::bail!("invalid place kind {kind}"),
        })
    }
}

/// A folder to start browsing from. `label`: a disk's own name, may be empty.
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Place {
    pub kind: PlaceKind,
    pub path: String,
    pub label: String,
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum Reply {
    Pending(Vec<Offer>),
    Incoming(Vec<Offer>),
    Ready { len: u64, modified_ms: i64, resume_offset: u64 },
    Stored { file: FilePath },
    Done,
    Text(String),
    /// `more`: another one follows. `skipped`: left out so far.
    Entries { items: Vec<Entry>, skipped: u32, more: bool },
    /// To `List` with an empty path.
    Places(Vec<Place>),
    Error { code: u16, message: String },
}

impl Reply {
    pub fn encode(&self) -> Result<Frame> {
        let mut out = BytesMut::new();
        match self {
            Self::Pending(items) | Self::Incoming(items) => {
                out.put_u8(if matches!(self, Self::Pending(_)) { 1 } else { 2 });
                put_count(&mut out, items.len())?;
                for offer in items {
                    offer.validate()?;
                    out.put_u128(offer.id);
                    put_text(&mut out, &offer.name)?;
                    out.put_u64(offer.len);
                    out.put_i64(offer.modified_ms);
                    out.put_u8(offer.kind as u8);
                }
            }
            Self::Ready { len, modified_ms, resume_offset } => {
                ensure!(resume_offset <= len, "resume offset exceeds file length");
                out.put_u8(3);
                out.put_u64(*len);
                out.put_i64(*modified_ms);
                out.put_u64(*resume_offset);
            }
            Self::Stored { file } => {
                out.put_u8(4);
                put_path(&mut out, file)?;
            }
            Self::Done => out.put_u8(5),
            Self::Text(text) => {
                validate_text(text)?;
                out.put_u8(6);
                out.extend_from_slice(text.as_bytes());
            }
            Self::Entries { items, skipped, more } => {
                out.put_u8(7);
                out.put_u8(u8::from(*more));
                out.put_u32(*skipped);
                out.put_u32(items.len() as u32);
                for item in items {
                    item.kind.check_file(item.len)?;
                    put_native_path(&mut out, &item.name)?;
                    out.put_u8(item.kind as u8);
                    out.put_u64(item.len);
                    out.put_i64(item.modified_ms);
                }
            }
            Self::Places(places) => {
                out.put_u8(8);
                put_count(&mut out, places.len())?;
                for place in places {
                    out.put_u8(place.kind as u8);
                    put_native_path(&mut out, &place.path)?;
                    put_text(&mut out, &place.label)?;
                }
            }
            Self::Error { code, message } => {
                out.put_u16(*code);
                put_text(&mut out, message)?;
                return Ok(Frame { kind: Kind::Error, payload: out.freeze() });
            }
        }
        Ok(Frame { kind: Kind::Reply, payload: out.freeze() })
    }

    pub fn decode(frame: Frame) -> Result<Self> {
        let mut p = frame.payload;
        let reply = match frame.kind {
            Kind::Error => Self::Error { code: p.try_get_u16()?, message: get_text(&mut p)? },
            Kind::Reply => match p.try_get_u8()? {
                tag @ (1 | 2) => {
                    let items = (0..get_count(&mut p)?).map(|_| {
                        let id = p.try_get_u128()?;
                        let name = get_text(&mut p)?;
                        let offer = Offer { id, name, len: p.try_get_u64()?, modified_ms: p.try_get_i64()?,
                            kind: EntryKind::read(&mut p)? };
                        offer.validate()?;
                        Ok(offer)
                    }).collect::<Result<_>>()?;
                    if tag == 1 { Self::Pending(items) } else { Self::Incoming(items) }
                }
                3 => {
                    let len = p.try_get_u64()?;
                    let modified_ms = p.try_get_i64()?;
                    let resume_offset = p.try_get_u64()?;
                    ensure!(resume_offset <= len, "resume offset exceeds file length");
                    Self::Ready { len, modified_ms, resume_offset }
                }
                4 => Self::Stored { file: get_path(&mut p)? },
                5 => Self::Done,
                6 => Self::Text(read_body(&mut p)?),
                7 => {
                    let more = p.try_get_u8()? == 1;
                    let skipped = p.try_get_u32()?;
                    // The count is the sender's word: nothing is reserved for it.
                    let items = (0..p.try_get_u32()?).map(|_| {
                        let name = get_native_path(&mut p)?;
                        let kind = EntryKind::read(&mut p)?;
                        let item = Entry { name, kind, len: p.try_get_u64()?, modified_ms: p.try_get_i64()? };
                        ensure!(!item.name.is_empty(), "missing entry name");
                        item.kind.check_file(item.len)?;
                        Ok(item)
                    }).collect::<Result<_>>()?;
                    Self::Entries { items, skipped, more }
                }
                8 => Self::Places((0..get_count(&mut p)?).map(|_| {
                    let kind = PlaceKind::read(&mut p)?;
                    let place = Place { kind, path: get_native_path(&mut p)?, label: get_text(&mut p)? };
                    ensure!(!place.path.is_empty(), "missing place path");
                    Ok(place)
                }).collect::<Result<_>>()?),
                tag => anyhow::bail!("unknown file reply kind {tag}"),
            },
            kind => anyhow::bail!("unexpected file reply kind {kind:?}"),
        };
        ensure!(!p.has_remaining(), "trailing bytes in file reply");
        Ok(reply)
    }
}

fn put_count(out: &mut BytesMut, n: usize) -> Result<()> {
    ensure!(n <= MAX_OFFERS, "too many entries in file reply");
    out.put_u16(n as u16);
    Ok(())
}

fn get_count(p: &mut Bytes) -> Result<usize> {
    let n = p.try_get_u16()? as usize;
    ensure!(n <= MAX_OFFERS, "too many entries in file reply");
    Ok(n)
}

impl Offer {
    fn validate(&self) -> Result<()> {
        if self.kind == EntryKind::Text {
            ensure!((1..=MAX_TEXT as u64).contains(&self.len), "invalid text size");
            ensure!(self.name.len() <= MAX_PATH && self.name.len() as u64 <= self.len, "invalid text preview");
            return validate_text(&self.name);
        }
        self.kind.check_file(self.len)?;
        ensure!(!self.name.is_empty() && !self.name.contains('/'), "expected one file name");
        let _ = path_parts(&self.name)?;
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn split_input_and_consecutive_frames() {
        let mut input = BytesMut::new();
        let encoded = Frame { kind: Kind::Data, payload: Bytes::from_static(b"chunk") }.encode().unwrap();
        input.extend_from_slice(&encoded[..7]);
        assert!(Frame::decode(&mut input).unwrap().is_none());
        assert_eq!(&input[..], &encoded[..7]);
        input.extend_from_slice(&encoded[7..]);
        input.extend_from_slice(&Frame { kind: Kind::Finish, payload: Bytes::new() }.encode().unwrap());
        let a = Frame::decode(&mut input).unwrap().unwrap();
        assert_eq!(a.kind, Kind::Data);
        assert_eq!(a.payload.as_ref(), b"chunk");
        assert_eq!(Frame::decode(&mut input).unwrap().unwrap().kind, Kind::Finish);
        assert!(input.is_empty());
    }

    #[test]
    fn rejects_bogus_header_before_body_arrives() {
        for head in [
            [0, 0, 0, 0, 1],
            [0, 0, 0, 1, 255],
            [0, 1, 0, 2, Kind::Data as u8],
            [0, 16, 0, 1, Kind::Reply as u8],
        ] {
            assert!(Frame::decode(&mut BytesMut::from(&head[..])).is_err());
        }
    }

    #[test]
    fn file_requests_are_exact() {
        let item = Request::PutInit {
            id: 0x1234,
            file: FilePath { relative: "reports/today".into() },
            len: u64::from(u32::MAX) + 1,
            modified_ms: -100,
            kind: EntryKind::File,
        };
        assert_eq!(Request::decode(item.encode().unwrap()).unwrap(), item);
        let mut frame = item.encode().unwrap();
        frame.payload.truncate(frame.payload.len() - 1);
        assert!(Request::decode(frame).is_err());
        let extra = Frame { kind: Kind::Pending, payload: Bytes::from_static(b"extra") };
        assert!(Request::decode(extra).is_err());
    }

    #[test]
    fn offers_are_bounded_and_claims_never_carry_paths() {
        let offer = Offer { id: 17, kind: EntryKind::File, name: "报告.pdf".into(), len: 512, modified_ms: 42 };
        assert!(Reply::Pending(vec![Offer { name: "foo/bar".into(), ..offer.clone() }]).encode().is_err());
        for request in [Request::Pending, Request::GetInit { id: 17, offset: 2 }, Request::Ack { id: 17 }, Request::Decline { id: 18 }] {
            assert_eq!(Request::decode(request.encode().unwrap()).unwrap(), request);
        }
        let reply = Reply::Pending(vec![offer]);
        assert_eq!(Reply::decode(reply.encode().unwrap()).unwrap(), reply);
        assert!(Reply::Ready { len: 1, modified_ms: 0, resume_offset: 2 }.encode().is_err());
        let bad = Frame { kind: Kind::Reply, payload: Bytes::from_static(&[2, 0, 129]) };
        assert!(Reply::decode(bad).is_err());
    }

    #[test]
    fn browsing_requests_and_entries_are_exact() {
        let requests = [
            Request::List { path: String::new(), recursive: false },
            Request::List { path: r"C:\Users\me\文档".into(), recursive: true },
            Request::Fetch { path: "/Users/me/a.txt".into(), offset: 3, len: 9, modified_ms: -1 },
            Request::PutInto {
                dir: "/Users/me".into(), id: 7, file: FilePath { relative: "a/b.txt".into() },
                len: 5, modified_ms: 6, kind: EntryKind::File,
            },
        ];
        for request in requests {
            assert_eq!(Request::decode(request.encode().unwrap()).unwrap(), request);
            let mut frame = request.encode().unwrap();
            frame.payload.truncate(frame.payload.len() - 1);
            assert!(Request::decode(frame).is_err());
        }
        assert!(Request::List { path: "a\0b".into(), recursive: false }.encode().is_err());
        assert!(Request::List { path: "a".repeat(MAX_PATH + 1), recursive: false }.encode().is_err());

        let file = Entry { name: "sub/报告.pdf".into(), kind: EntryKind::File, len: 512, modified_ms: 42 };
        let folder = Entry { name: "sub".into(), kind: EntryKind::Directory, len: 0, modified_ms: 1 };
        let reply = Reply::Entries { items: vec![folder.clone(), file], skipped: 2, more: true };
        assert_eq!(Reply::decode(reply.encode().unwrap()).unwrap(), reply);
        let wrong = Reply::Entries { items: vec![Entry { len: 1, ..folder }], skipped: 0, more: false };
        assert!(wrong.encode().is_err());
        let disk = Place { kind: PlaceKind::Disk, path: r"D:\".into(), label: "数据".into() };
        let music = Place { kind: PlaceKind::Music, path: "/Users/me/Music".into(), label: String::new() };
        let reply = Reply::Places(vec![disk.clone(), music]);
        assert_eq!(Reply::decode(reply.encode().unwrap()).unwrap(), reply);
        let nowhere = Reply::Places(vec![Place { path: String::new(), ..disk }]);
        assert!(Reply::decode(nowhere.encode().unwrap()).is_err());
        let endless = Bytes::from_static(&[7, 0, 0, 0, 0, 0, 255, 255, 255, 255]);
        assert!(Reply::decode(Frame { kind: Kind::Reply, payload: endless }).is_err());
    }

    #[test]
    fn text_is_utf8_not_a_path_and_bounded_in_bytes() {
        let link = "https://example.test/a:b/你好";
        let offer = Offer { id: 1, kind: EntryKind::Text, name: link.into(), len: link.len() as u64, modified_ms: 0 };
        let pending = Reply::Pending(vec![offer]);
        assert_eq!(Reply::decode(pending.encode().unwrap()).unwrap(), pending);
        let body = "文".repeat(MAX_TEXT / 3) + "a";
        assert_eq!(body.len(), MAX_TEXT);
        let put = Request::PutText { id: 1, text: body.clone() };
        assert_eq!(Request::decode(put.encode().unwrap()).unwrap(), put);
        let reply = Reply::Text(body.clone());
        assert_eq!(Reply::decode(reply.encode().unwrap()).unwrap(), reply);
        assert!(Request::PutText { id: 1, text: body + "a" }.encode().is_err());
        let mut oversized = vec![6];
        oversized.extend(vec![b'a'; MAX_TEXT + 1]);
        assert!(Reply::decode(Frame { kind: Kind::Reply, payload: oversized.into() }).is_err());
        assert!(Reply::decode(Frame { kind: Kind::Reply, payload: Bytes::from_static(&[6, 255]) }).is_err());
    }

    #[test]
    fn wire_paths_are_root_relative() {
        for invalid in ["/a", "a//b", "a/", ".", "a/../b", "a\\..\\b", "C:/a", "a:stream", "a\0b"] {
            assert!(path_parts(invalid).is_err(), "{invalid:?}");
        }
        assert_eq!(path_parts("").unwrap().count(), 0);
        assert_eq!(path_parts("资料/a.txt").unwrap().collect::<Vec<_>>(), ["资料", "a.txt"]);
    }
}
