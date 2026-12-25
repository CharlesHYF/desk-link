/*!
 * 写日志时把 IP 地址换成它的类别，例如 `<内网 IP>`
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    io::{Result, Write},
    net::{IpAddr, Ipv4Addr, Ipv6Addr},
};

/// 终端颜色代码的开头
const COLOR_START: &str = "\u{1b}[";

/// 把文字里的 IP 换成类别，端口保留，本机回环和全零地址不变。
pub fn hide_addresses(text: &str) -> String {
    let mut output = String::with_capacity(text.len());
    let mut is_start = true;
    let mut rest = text;
    while let Some(letter) = rest.chars().next() {
        let length = if rest.starts_with(COLOR_START) {
            // 颜色代码以字母结尾，紧跟在后面的地址仍算一个词的开头。
            is_start = true;
            rest.find(|letter: char| letter.is_ascii_alphabetic()).map_or(rest.len(), |at| at + 1)
        } else if is_start && let Some((length, address)) = match_address(rest) {
            is_start = false;
            if is_private(address) {
                output.push('<');
                output.push_str(describe_address(address));
                output.push('>');
                rest = &rest[length..];
                continue;
            }
            length
        } else {
            is_start = !letter.is_ascii_alphanumeric();
            letter.len_utf8()
        };
        output.push_str(&rest[..length]);
        rest = &rest[length..];
    }
    output
}

/// 判断 `rest` 是不是以 IP 地址开头，返回地址文字的长度和地址。
pub fn match_address(rest: &str) -> Option<(usize, IpAddr)> {
    let run = take_run(rest, |letter| letter.is_ascii_hexdigit() || letter == ':' || letter == '.');
    if run.matches(':').count() >= 2 && !is_word_next(rest, run.len()) {
        let text = run.trim_end_matches(['.', ':']);
        // 去掉结尾的 "::" 会改变地址，所以先按原样解析。
        for candidate in [run, text] {
            if let Ok(address) = candidate.parse::<Ipv6Addr>() {
                return Some((candidate.len(), IpAddr::V6(address).to_canonical()));
            }
        }
    }
    let run = take_run(rest, |letter| letter.is_ascii_digit() || letter == '.');
    if is_word_next(rest, run.len()) {
        return None;
    }
    let text = run.trim_end_matches('.');
    let address = text.parse::<Ipv4Addr>().ok()?;
    Some((text.len(), IpAddr::V4(address)))
}

/// 本机回环和全零地址看不出用户的网络，不用去掉。
pub fn is_private(address: IpAddr) -> bool {
    !address.is_loopback() && !address.is_unspecified()
}

pub fn describe_address(address: IpAddr) -> &'static str {
    match address {
        IpAddr::V4(address) => match address.octets() {
            [100, 64..=127, ..] => "Tailscale-IP",
            // 代理软件的 TUN 模式用这一段作为假地址。
            [198, 18..=19, ..] => "代理虚拟 IP",
            _ if address.is_private() || address.is_link_local() => "内网 IP",
            _ => "公网 IP",
        },
        IpAddr::V6(address) => match address.segments() {
            [0xfd7a, 0x115c, 0xa1e0, ..] => "Tailscale-IP",
            _ if address.is_unique_local() || address.is_unicast_link_local() => "内网 IPv6",
            _ => "公网 IPv6",
        },
    }
}

/// 依赖库的日志不经过 `log!`，写出前同样去掉 IP。
pub struct AddressFilter<W>(pub W);

impl<W: Write> Write for AddressFilter<W> {
    /// 日志库每次写入完整的一行，地址不会被分成两次。
    fn write(&mut self, bytes: &[u8]) -> Result<usize> {
        self.0.write_all(hide_addresses(&String::from_utf8_lossy(bytes)).as_bytes())?;
        Ok(bytes.len())
    }

    fn flush(&mut self) -> Result<()> {
        self.0.flush()
    }
}

/// 取开头连续符合条件的一段。
pub fn take_run(text: &str, is_inside: impl Fn(char) -> bool) -> &str {
    let end = text.find(|letter: char| !is_inside(letter)).unwrap_or(text.len());
    &text[..end]
}

/// 判断 `at` 处是不是还连着字母或数字。
pub fn is_word_next(text: &str, at: usize) -> bool {
    text[at..].chars().next().is_some_and(|letter| letter.is_ascii_alphanumeric())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn addresses_become_their_kind_and_keep_the_port() {
        for (line, expected) in [
            ("found 1a2b3c4d5e on the LAN at 192.168.1.20:47830", "found 1a2b3c4d5e on the LAN at <内网 IP>:47830"),
            ("met 1a2b via direct [2001:db8::5]:47830, 20 ms", "met 1a2b via direct [<公网 IPv6>]:47830, 20 ms"),
            ("addresses now: 203.0.113.9, fe80::1, 10.0.0.2", "addresses now: <公网 IP>, <内网 IPv6>, <内网 IP>"),
            ("Tailscale 100.101.102.103:1 fd7a:115c:a1e0::1", "Tailscale <Tailscale-IP>:1 <Tailscale-IP>"),
            ("leaves from 198.18.0.1.", "leaves from <代理虚拟 IP>."),
            ("relay https://203.0.113.7:7843/", "relay https://<公网 IP>:7843/"),
            ("[::ffff:203.0.113.9]:1", "[<公网 IP>]:1"),
        ] {
            assert_eq!(hide_addresses(line), expected);
        }
    }

    #[test]
    fn other_numbers_stay() {
        for line in [
            "[   1.234] picture 1920x1080@59.94 at 12:34:56, v1.3.6",
            "driver 31.0.101.2111, error 0x887A0004, a1:b2:c3:d4:e5:f6",
            "node: listening on 0.0.0.0:47830, [::]:47830, 127.0.0.1:80, [::1]:80",
            "rc_net::select: 20000000 bps, 设备「书房」 iroh::socket",
            "",
        ] {
            assert_eq!(hide_addresses(line), line);
        }
    }

    #[test]
    fn library_logs_with_colors_are_filtered() {
        let mut filter = AddressFilter(Vec::new());
        let line = "\u{1b}[33m WARN\u{1b}[0m \u{1b}[3maddr\u{1b}[0m\u{1b}[2m=\u{1b}[0m203.0.113.9:5\n";
        assert!(matches!(filter.write(line.as_bytes()), Ok(length) if length == line.len()));
        let expected = "\u{1b}[33m WARN\u{1b}[0m \u{1b}[3maddr\u{1b}[0m\u{1b}[2m=\u{1b}[0m<公网 IP>:5\n";
        assert_eq!(String::from_utf8_lossy(&filter.0), expected);
    }
}
