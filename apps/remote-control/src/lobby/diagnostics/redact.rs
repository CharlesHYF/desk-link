/*!
 * 去掉文字里的 IP、设备 ID、名字、密码和连接码，同一个值始终换成同一个代号
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    collections::BTreeMap,
    net::{IpAddr, Ipv4Addr, Ipv6Addr},
};

use iroh::EndpointId;

const SHORT_ID_LENGTH: usize = 10;
const TINY_ID_LENGTH: usize = 6;
const FULL_ID_LENGTH: usize = 64;
/// 完整设备 ID 的另一种写法（z-base-32）的长度
const DNS_ID_LENGTH: usize = 52;
/// 比短 ID 长的十六进制串可能是签名或令牌
const TOKEN_LENGTH: usize = 32;
const MAC_LENGTH: usize = 17;
const CODE_LENGTH: usize = 8;
const CODE_ALPHABET: &str = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
const CONNECTION_CODES: [&str; 4] = ["rc1", "rcr1", "rcb1", "rcd1"];
const MIN_CONNECTION_CODE: usize = 12;
const URL_SCHEMES: [&str; 4] = ["https://", "http://", "wss://", "ws://"];
/// 公开的服务地址不涉及用户，保留下来才能看出走的是哪个节点
const PUBLIC_HOSTS: [&str; 3] = ["relay.n0.iroh.link", "docs.iroh.computer", "github.com"];
const USER_FOLDERS: [&str; 4] = ["/users/", "\\users\\", "\\\\users\\\\", "/home/"];
/// 写给用户看的提示在日志里的开头
const NOTICE_MARKS: [&str; 2] = ["lobby: ", "notice: "];
const QUOTES: [(char, char); 2] = [('「', '」'), ('"', '"')];

/// 已知的名字和要换成的代号。
struct Known {
    lower: String,
    alias: String,
}

#[derive(Default)]
pub struct Redactor {
    known: Vec<Known>,
    /// 原值到代号
    aliases: BTreeMap<String, String>,
    /// 每一类代号用到了几号
    counts: BTreeMap<&'static str, usize>,
}

impl Redactor {
    /// 登记一台电脑，它的 ID 和名字使用同一个代号。
    pub fn add_device(&mut self, device: &EndpointId, name: &str) -> String {
        let alias = self.name_device(&device.fmt_short().to_string());
        self.add_name(name, &alias);
        alias
    }

    /// 登记本机，代号固定为 `<本机>`。
    pub fn add_this_computer(&mut self, short_id: &str, names: &[String]) {
        let alias = "<本机>";
        if short_id.len() >= SHORT_ID_LENGTH {
            self.aliases.insert(short_id[..SHORT_ID_LENGTH].to_owned(), alias.to_owned());
        }
        for name in names {
            self.add_name(name, alias);
        }
    }

    /// 登记一个要整体替换的词，太短的词会误伤正文，不登记。
    pub fn add_name(&mut self, name: &str, alias: &str) {
        let lower = name.trim().to_ascii_lowercase();
        if lower.chars().count() < 2 || self.known.iter().any(|known| known.lower == lower) {
            return;
        }
        self.known.push(Known { lower, alias: alias.to_owned() });
        // 名字可能互相包含，长的先换。
        self.known.sort_by_key(|known| std::cmp::Reverse(known.lower.len()));
    }

    pub fn redact(&mut self, text: &str) -> String {
        let text = remove_colors(text);
        self.collect_devices(&text);
        let mut output = String::with_capacity(text.len());
        for line in text.lines() {
            let line = hide_user_folder(line);
            let line = self.replace_known(&line);
            let has_notice = NOTICE_MARKS.iter().any(|mark| line.contains(mark));
            let line = if has_notice { hide_quoted(&line) } else { line };
            output.push_str(&self.replace_patterns(&line));
            output.push('\n');
        }
        output
    }

    /// 先登记全文的设备 ID，这样 6 位的写法出现在前面也能认出来。
    fn collect_devices(&mut self, text: &str) {
        for word in text.split(|letter: char| !letter.is_ascii_alphanumeric()) {
            if is_lower_hex(word) && (word.len() == SHORT_ID_LENGTH || word.len() == FULL_ID_LENGTH) {
                self.name_device(word);
            }
        }
    }

    fn name_device(&mut self, id: &str) -> String {
        self.name_value("设备", &id[..SHORT_ID_LENGTH])
    }

    fn name_value(&mut self, kind: &'static str, value: &str) -> String {
        if let Some(alias) = self.aliases.get(value) {
            return alias.clone();
        }
        let count = self.counts.entry(kind).or_default();
        *count += 1;
        let alias = format!("<{kind}-{count}>");
        self.aliases.insert(value.to_owned(), alias.clone());
        alias
    }

    fn replace_known(&self, line: &str) -> String {
        let mut line = line.to_owned();
        for known in &self.known {
            // 只转换 ASCII 大小写，所以两个字符串的字节位置一一对应。
            let lower = line.to_ascii_lowercase();
            let mut output = String::with_capacity(line.len());
            let mut copied = 0;
            for (start, found) in lower.match_indices(&known.lower) {
                let end = start + found.len();
                if !is_whole_word(&line, start, end) {
                    continue;
                }
                output.push_str(&line[copied..start]);
                output.push_str(&known.alias);
                copied = end;
            }
            output.push_str(&line[copied..]);
            line = output;
        }
        line
    }

    fn replace_patterns(&mut self, line: &str) -> String {
        let mut output = String::with_capacity(line.len());
        let mut previous = ' ';
        let mut rest = line;
        while let Some(letter) = rest.chars().next() {
            let is_start = !previous.is_ascii_alphanumeric();
            if is_start && let Some((length, alias)) = self.match_secret(rest) {
                output.push_str(&alias);
                rest = &rest[length..];
                previous = '>';
                continue;
            }
            output.push(letter);
            previous = letter;
            rest = &rest[letter.len_utf8()..];
        }
        output
    }

    /// 判断 `rest` 开头是不是要去掉的内容，返回它的长度和代号。
    fn match_secret(&mut self, rest: &str) -> Option<(usize, String)> {
        self.match_url(rest)
            .or_else(|| match_mac(rest))
            .or_else(|| self.match_address(rest))
            .or_else(|| match_email(rest))
            .or_else(|| match_find_id(rest))
            .or_else(|| self.match_word(rest))
    }

    fn match_url(&mut self, rest: &str) -> Option<(usize, String)> {
        let scheme = URL_SCHEMES.iter().find(|scheme| rest.starts_with(**scheme))?;
        let is_end = |letter: char| letter.is_whitespace() || "\"'<>),;]}，。）」".contains(letter);
        // IPv6 主机写在方括号里，里面的 ']' 不是结尾。
        let host_start = scheme.len();
        let skipped =
            if rest[host_start..].starts_with('[') { rest[host_start..].find(']').map_or(0, |at| at + 1) } else { 0 };
        let end = rest[host_start + skipped..].find(is_end).map_or(rest.len(), |at| host_start + skipped + at);
        let address = &rest[host_start..end];
        let host = address.split(['/', ':', '?']).next().unwrap_or_default().trim_end_matches('.');
        let is_public = PUBLIC_HOSTS
            .iter()
            .any(|public| host == *public || host.strip_suffix(public).is_some_and(|prefix| prefix.ends_with('.')));
        if address.is_empty() {
            return None;
        }
        let shown = if is_public { address.to_owned() } else { self.name_value("网址", address) };
        Some((end, format!("{scheme}{shown}")))
    }

    fn match_address(&mut self, rest: &str) -> Option<(usize, String)> {
        let run = take_run(rest, |letter| letter.is_ascii_hexdigit() || letter == ':' || letter == '.');
        if run.matches(':').count() >= 2 && !is_word_next(rest, run.len()) {
            let text = run.trim_end_matches(['.', ':']);
            // 去掉结尾的 "::" 会改变地址，所以先按原样解析。
            for candidate in [run, text] {
                if let Ok(address) = candidate.parse::<Ipv6Addr>() {
                    return Some((candidate.len(), self.name_address(IpAddr::V6(address))?));
                }
            }
        }
        let run = take_run(rest, |letter| letter.is_ascii_digit() || letter == '.');
        let text = run.trim_end_matches('.');
        if is_word_next(rest, run.len()) {
            return None;
        }
        let address = text.parse::<Ipv4Addr>().ok()?;
        Some((text.len(), self.name_address(IpAddr::V4(address))?))
    }

    /// 本机回环和全零地址不涉及隐私，返回 None 保持原样。
    fn name_address(&mut self, address: IpAddr) -> Option<String> {
        let address = address.to_canonical();
        if address.is_loopback() || address.is_unspecified() {
            return None;
        }
        Some(self.name_value(describe_address(address), &address.to_string()))
    }

    fn match_word(&mut self, rest: &str) -> Option<(usize, String)> {
        let word = take_run(rest, |letter| letter.is_ascii_alphanumeric());
        let length = word.len();
        if length >= MIN_CONNECTION_CODE && CONNECTION_CODES.iter().any(|prefix| word.starts_with(prefix)) {
            return Some((length, "<连接码>".to_owned()));
        }
        if is_lower_hex(word) {
            if length == SHORT_ID_LENGTH || length == FULL_ID_LENGTH {
                return Some((length, self.name_device(word)));
            }
            if length == TINY_ID_LENGTH {
                let found = self.aliases.iter().find(|(id, _)| id.len() == SHORT_ID_LENGTH && id.starts_with(word));
                return found.map(|(_, alias)| (length, alias.clone()));
            }
        }
        if length >= TOKEN_LENGTH && word.chars().all(|letter| letter.is_ascii_hexdigit()) {
            return Some((length, "<密钥或校验值>".to_owned()));
        }
        if length == DNS_ID_LENGTH && word.chars().all(|letter| letter.is_ascii_lowercase() || letter.is_ascii_digit())
        {
            return Some((length, "<设备 ID>".to_owned()));
        }
        let is_code = length == CODE_LENGTH
            && word.chars().all(|letter| CODE_ALPHABET.contains(letter))
            && word.chars().any(|letter| letter.is_ascii_uppercase());
        is_code.then(|| (length, "<验证码>".to_owned()))
    }
}

fn describe_address(address: IpAddr) -> &'static str {
    match address {
        IpAddr::V4(address) => {
            let [first, second, ..] = address.octets();
            if first == 100 && (64..128).contains(&second) {
                "Tailscale-IP"
            } else if address.is_private() || address.is_link_local() {
                "内网 IP"
            } else {
                "公网 IP"
            }
        }
        IpAddr::V6(address) => {
            let first = address.segments()[0];
            if address.segments()[..3] == [0xfd7a, 0x115c, 0xa1e0] {
                "Tailscale-IP"
            } else if first & 0xfe00 == 0xfc00 || first & 0xffc0 == 0xfe80 {
                "内网 IPv6"
            } else {
                "公网 IPv6"
            }
        }
    }
}

fn match_mac(rest: &str) -> Option<(usize, String)> {
    let text = rest.get(..MAC_LENGTH)?;
    let separator = text.chars().nth(2).filter(|letter| matches!(letter, ':' | '-'))?;
    let groups: Vec<&str> = text.split(separator).collect();
    let is_mac = groups.len() == 6
        && groups.iter().all(|group| group.len() == 2 && group.chars().all(|letter| letter.is_ascii_hexdigit()));
    let next = rest[MAC_LENGTH..].chars().next();
    let is_longer = next.is_some_and(|letter| letter.is_ascii_alphanumeric() || letter == separator);
    (is_mac && !is_longer).then(|| (MAC_LENGTH, "<网卡地址>".to_owned()))
}

fn match_email(rest: &str) -> Option<(usize, String)> {
    let user = take_run(rest, |letter| letter.is_ascii_alphanumeric() || "._%+-".contains(letter));
    let domain = rest[user.len()..].strip_prefix('@')?;
    let domain =
        take_run(domain, |letter| letter.is_ascii_alphanumeric() || ".-".contains(letter)).trim_end_matches('.');
    // "1920x1080@59.94" 这样的画面参数不是邮箱，最后一段必须是字母。
    let is_domain = domain.rsplit_once('.').is_some_and(|(host, top)| {
        !host.is_empty() && top.len() >= 2 && top.chars().all(|letter| letter.is_ascii_alphabetic())
    });
    (!user.is_empty() && is_domain).then(|| (user.len() + 1 + domain.len(), "<邮箱>".to_owned()))
}

/// 9 位设备 ID，可能写成 "123456789"、"123 456 789" 或 "123-456-789"。
fn match_find_id(rest: &str) -> Option<(usize, String)> {
    let digits = take_run(rest, |letter| letter.is_ascii_digit());
    let length = match digits.len() {
        9 => 9,
        3 => {
            let separator = rest[3..].chars().next().filter(|letter| matches!(letter, ' ' | '-'))?;
            let text = rest.get(..11)?;
            let is_grouped = text.split(separator).map(str::len).eq([3, 3, 3])
                && text.chars().all(|letter| letter.is_ascii_digit() || letter == separator);
            is_grouped.then_some(11)?
        }
        _ => return None,
    };
    (!digits.starts_with('0') && !is_word_next(rest, length)).then(|| (length, "<设备 ID>".to_owned()))
}

/// 去掉终端颜色代码，它结尾的字母会和后面的地址连成一个词。
fn remove_colors(text: &str) -> String {
    let mut output = String::with_capacity(text.len());
    let mut rest = text;
    while let Some((before, after)) = rest.split_once("\u{1b}[") {
        output.push_str(before);
        let end = after.find(|letter: char| letter.is_ascii_alphabetic()).map_or(after.len(), |at| at + 1);
        rest = &after[end..];
    }
    output.push_str(rest);
    output
}

/// 把用户目录里的用户名换掉。
fn hide_user_folder(line: &str) -> String {
    let mut line = line.to_owned();
    for folder in USER_FOLDERS {
        let mut from = 0;
        while let Some(found) = line[from..].to_ascii_lowercase().find(folder) {
            let start = from + found + folder.len();
            let tail = &line[start..];
            // 路径没有写到下一级时，名字到空白或引号为止。
            let end = tail.find(['/', '\\']).unwrap_or_else(|| {
                tail.find(|letter: char| letter.is_whitespace() || "\"')".contains(letter)).unwrap_or(tail.len())
            });
            let is_shared = matches!(tail[..end].to_ascii_lowercase().as_str(), "" | "public" | "shared" | "<用户>");
            if !is_shared {
                line.replace_range(start..start + end, "<用户>");
            }
            from = start;
        }
    }
    line
}

/// 给用户看的提示把设备名写在引号里，已删除的设备查不到名字，所以引号里的内容全部去掉。
fn hide_quoted(line: &str) -> String {
    let mut line = line.to_owned();
    for (open, close) in QUOTES {
        let mut output = String::with_capacity(line.len());
        let mut rest = line.as_str();
        while let Some((before, inside)) = rest.split_once(open) {
            let Some((quoted, after)) = inside.split_once(close) else { break };
            let shown = if quoted.starts_with('<') { quoted } else { "<名称>" };
            output.push_str(before);
            output.push(open);
            output.push_str(shown);
            output.push(close);
            rest = after;
        }
        output.push_str(rest);
        line = output;
    }
    line
}

fn take_run(text: &str, is_inside: impl Fn(char) -> bool) -> &str {
    let end = text.find(|letter: char| !is_inside(letter)).unwrap_or(text.len());
    &text[..end]
}

fn is_lower_hex(word: &str) -> bool {
    !word.is_empty() && word.chars().all(|letter| matches!(letter, '0'..='9' | 'a'..='f'))
}

fn is_word_next(text: &str, at: usize) -> bool {
    text[at..].chars().next().is_some_and(|letter| letter.is_ascii_alphanumeric())
}

/// 英文名字两边不能紧挨着字母或数字，避免把别的单词切开。
fn is_whole_word(line: &str, start: usize, end: usize) -> bool {
    let is_joined = |first: Option<char>, second: Option<char>| {
        first.is_some_and(|letter| letter.is_ascii_alphanumeric())
            && second.is_some_and(|letter| letter.is_ascii_alphanumeric())
    };
    let found = &line[start..end];
    !is_joined(line[..start].chars().next_back(), found.chars().next())
        && !is_joined(found.chars().next_back(), line[end..].chars().next())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn device(seed: u8) -> EndpointId {
        iroh::SecretKey::from_bytes(&[seed; 32]).public()
    }

    fn redact(text: &str) -> String {
        Redactor::default().redact(text).trim_end_matches('\n').to_owned()
    }

    #[test]
    fn addresses_become_stable_aliases_and_keep_their_ports() {
        let text = "a 192.168.1.20:47830, b 203.0.113.9:5; c 192.168.1.20 d [2001:db8::5]:47830 e 100.101.102.103.";
        assert_eq!(
            redact(text),
            "a <内网 IP-1>:47830, b <公网 IP-1>:5; c <内网 IP-1> d [<公网 IPv6-1>]:47830 e <Tailscale-IP-1>."
        );
        assert_eq!(redact("fe80::1%en0 fd7a:115c:a1e0::1"), "<内网 IPv6-1>%en0 <Tailscale-IP-1>");
        assert_eq!(redact("[::ffff:203.0.113.9]:1 203.0.113.9"), "[<公网 IP-1>]:1 <公网 IP-1>");
        assert_eq!(redact("listening on 2001:db8:1::, next"), "listening on <公网 IPv6-1>, next");
    }

    #[test]
    fn harmless_numbers_and_names_stay() {
        for text in [
            "[   1.234] picture 1920x1080@59.94 at 12:34:56, v1.3.6",
            "error 0x887A0004, NV12, DISPLAY1, 127.0.0.1:80, [::1]:80, 0.0.0.0",
            "rc_net::select: 20000000 bps, 4096 bytes, iroh::socket",
            "relay https://use1-1.relay.n0.iroh.link./ is home",
            "==== lobby started 2026-12-24 02:10:00, v1.3.6, pid 81234",
        ] {
            assert_eq!(redact(text), text);
        }
    }

    #[test]
    fn a_device_has_one_alias_in_every_form() {
        let (first, other) = (device(1), device(2));
        let short = first.fmt_short().to_string();
        let mut redactor = Redactor::default();
        assert_eq!(redactor.add_device(&first, "Office PC"), "<设备-1>");
        let text = format!("{} | {first} | {short} | office pc | {other}", &short[..6]);
        assert_eq!(redactor.redact(&text), "<设备-1> | <设备-1> | <设备-1> | <设备-1> | <设备-2>\n");
    }

    #[test]
    fn terminal_colors_do_not_hide_a_value() {
        let text = "\u{1b}[3mremote\u{1b}[0m=\u{1b}[2m49116fdff6\u{1b}[0m at \u{1b}[1m203.0.113.9\u{1b}[0m";
        assert_eq!(redact(text), "remote=<设备-1> at <公网 IP-1>");
    }

    #[test]
    fn a_name_inside_another_word_stays() {
        let mut redactor = Redactor::default();
        redactor.add_name("mac", "<本机>");
        redactor.add_name("书房", "<设备-9>");
        assert_eq!(redactor.redact("machine Mac macOS 在书房里"), "machine <本机> macOS 在<设备-9>里\n");
    }

    #[test]
    fn codes_accounts_and_hardware_addresses_are_removed() {
        assert_eq!(redact("code WRNG2345 id 493 327 013 or 493327013"), "code <验证码> id <设备 ID> or <设备 ID>");
        assert_eq!(redact("rc1Abcdefghijkmn a1:b2:c3:d4:e5:f6 me@example.com"), "<连接码> <网卡地址> <邮箱>");
        assert_eq!(redact("open https://login.example.com/a/1f2e3d, then"), "open https://<网址-1>, then");
        assert_eq!(redact(&"ab".repeat(64)), "<密钥或校验值>");
    }

    #[test]
    fn user_folders_and_quoted_names_are_removed() {
        assert_eq!(redact("/Users/li.lei/Library/x.log"), "/Users/<用户>/Library/x.log");
        assert_eq!(
            redact(r"C:\Users\Li Lei\AppData and C:\Users\Public\x"),
            r"C:\Users\<用户>\AppData and C:\Users\Public\x"
        );
        assert_eq!(redact(r#""C:\\Users\\Li\\a""#), r#""C:\\Users\\<用户>\\a""#);
        assert_eq!(redact("[ 1.0] lobby: 「旧电脑」正在重启"), "[ 1.0] lobby: 「<名称>」正在重启");
        assert_eq!(redact("notice: \"Old PC\" did not respond"), "notice: \"<名称>\" did not respond");
    }
}
