/*!
 * 组装和解析 "复制并分享" 的文字
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use rc_ident::conn_code::ConnCode;

use super::find_id::FindId;
use super::secret::{CODE_LENGTH, SecretKind};
use crate::i18n::tr;

/// 要连的是哪台电脑。
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Target {
    /// 分享文字里带的完整地址
    Address(ConnCode),
    /// 9 位设备 ID
    Id(FindId),
}

/// 从用户粘贴或输入的文字里读出的内容。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Shared {
    pub target: Target,
    pub code: Option<String>,
}

/// 组装分享文字，对方整段粘贴就能连接。
pub fn build_text(id: FindId, code: &str, address: &str) -> String {
    let intro = tr(
        "用 DeskLink 远程协助我的电脑：复制整段文字，打开 DeskLink 的远程协助，粘贴后点连接。",
        "Help me on my computer with DeskLink: copy this whole message, open Remote Assist in DeskLink, paste it and press Connect.",
    );
    let id_label = tr("设备 ID", "Device ID");
    let code_label = tr("验证码", "Code");
    let address_label = tr("地址", "Address");
    format!("{intro}\n{id_label}: {id}\n{code_label}: {code}\n{address_label}: {address}\n")
}

/// 解析粘贴的文字或手输的设备 ID，两样都没有时返回 None。
pub fn parse_text(text: &str) -> Option<Shared> {
    let code = find_code(text);
    if let Some((address, _)) = ConnCode::find(text) {
        return Some(Shared { target: Target::Address(address), code });
    }
    let id =
        FindId::parse(text).or_else(|| find_labelled(text, &["设备 ID", "设备ID", "Device ID"], parse_leading_id))?;
    Some(Shared { target: Target::Id(id), code })
}

/// 设备 ID 后面可能还有别的文字，只取开头的数字和分隔符。
fn parse_leading_id(rest: &str) -> Option<FindId> {
    let end = rest.find(|letter: char| !letter.is_ascii_digit() && !matches!(letter, ' ' | '-')).unwrap_or(rest.len());
    FindId::parse(&rest[..end])
}

fn find_code(text: &str) -> Option<String> {
    find_labelled(text, &["验证码", "Code"], |rest| {
        // 验证码后面可能还有别的文字，只取前面的 8 位。
        let head: String = rest.trim_start().chars().take(CODE_LENGTH).collect();
        SecretKind::Code.normalize(rest).or_else(|| SecretKind::Code.normalize(&head))
    })
}

/// 在每一行里找标签，把标签后面的文字交给 `parse`。
fn find_labelled<T>(text: &str, labels: &[&str], parse: impl Fn(&str) -> Option<T>) -> Option<T> {
    for line in text.lines() {
        for label in labels {
            let Some((_, rest)) = line.split_once(label) else { continue };
            let rest = rest.trim_start().trim_start_matches([':', '：']);
            if let Some(found) = parse(rest) {
                return Some(found);
            }
        }
    }
    None
}

#[cfg(test)]
mod tests {
    use iroh::SecretKey;
    use rc_ident::conn_code::Find;

    use super::*;

    fn address() -> ConnCode {
        let device = SecretKey::from_bytes(&[7; 32]).public();
        ConnCode { device, token: [0; 8], find: Find::Public(3), addrs: vec!["192.0.2.7:47830".parse().unwrap()] }
    }

    #[test]
    fn a_shared_text_can_be_pasted_whole() {
        let id = FindId::of_device(&address().device);
        let text = build_text(id, "ABCD2345", &address().encode());
        for pasted in [text.clone(), format!("转发：\r\n{}", text.replace('\n', "\r\n")), text.replace('\n', "  \n  ")]
        {
            let shared = parse_text(&pasted).unwrap();
            assert_eq!(shared.target, Target::Address(address()));
            assert_eq!(shared.code.as_deref(), Some("ABCD2345"));
        }
        // 聊天软件可能截掉最后一行，剩下的设备 ID 仍然能用。
        let without_address = text.split("地址").next().and_then(|head| head.split("Address").next()).unwrap();
        assert_eq!(parse_text(without_address), Some(Shared { target: Target::Id(id), code: Some("ABCD2345".into()) }));
    }

    #[test]
    fn an_id_and_a_code_can_share_one_line() {
        let expected =
            Shared { target: Target::Id(FindId::parse("123456789").unwrap()), code: Some("ABCD2345".into()) };
        for text in ["设备 ID：123456789，验证码：abcd2345 谢谢", "Device ID: 123 456 789, Code: ABCD-2345"] {
            assert_eq!(parse_text(text), Some(expected.clone()), "{text}");
        }
    }

    #[test]
    fn a_typed_id_or_address_has_no_code() {
        assert_eq!(
            parse_text("123 456 789"),
            Some(Shared { target: Target::Id(FindId::parse("123456789").unwrap()), code: None })
        );
        assert_eq!(parse_text(&address().encode()), Some(Shared { target: Target::Address(address()), code: None }));
        for wrong in ["", "你好", "ABCD2345", "rc1broken"] {
            assert_eq!(parse_text(wrong), None, "{wrong}");
        }
    }
}
