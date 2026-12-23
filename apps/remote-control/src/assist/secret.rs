/*!
 * 生成和规范验证码与固定密码，并计算核对用的 Argon2id 结果
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use anyhow::{Result, anyhow};
use argon2::{Algorithm, Argon2, Params, Version};
use serde::{Deserialize, Serialize};

use crate::i18n::tr;

pub const SALT_BYTES: usize = 16;
pub const KEY_BYTES: usize = 32;
pub const CODE_LENGTH: usize = 8;
pub const MIN_PASSWORD_LENGTH: usize = 8;
pub const MAX_PASSWORD_LENGTH: usize = 64;
const NEW_PASSWORD_LENGTH: usize = 10;

/// 去掉 I、O、0、1 后正好 32 个字符，随机字节取低 5 位时每个字符的概率相同。
const CODE_ALPHABET: &[u8; 32] = b"ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
const PASSWORD_ALPHABET: &[u8; 32] = b"abcdefghijkmnpqrstuvwxyz23456789";

/// Argon2id 参数属于两端协议的一部分，改动后新旧版本会互相核对不通过。
const MEMORY_KIB: u32 = 19 * 1024;
const PASSES: u32 = 2;
const LANES: u32 = 1;

/// 对方输入的是哪一种。
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum SecretKind {
    /// 临时验证码
    Code,
    /// 固定密码
    Password,
}

impl SecretKind {
    pub const ALL: [SecretKind; 2] = [SecretKind::Code, SecretKind::Password];

    /// 规范用户输入的文字，格式不符时返回 None。
    pub fn normalize(self, typed: &str) -> Option<String> {
        match self {
            SecretKind::Code => normalize_code(typed),
            SecretKind::Password => check_password(typed).ok().map(str::to_owned),
        }
    }
}

/// 固定密码不符合要求的原因。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum PasswordProblem {
    TooShort,
    TooLong,
    /// 含空格、中文或其他不能直接输入的字符
    BadCharacter,
    NeedsLetterAndDigit,
}

impl PasswordProblem {
    pub fn text(self) -> &'static str {
        match self {
            PasswordProblem::TooShort => tr("固定密码至少 8 位", "Use at least 8 characters"),
            PasswordProblem::TooLong => tr("固定密码最多 64 位", "Use at most 64 characters"),
            PasswordProblem::BadCharacter => {
                tr("固定密码只能用英文字母、数字和符号", "Use only English letters, digits and symbols")
            }
            PasswordProblem::NeedsLetterAndDigit => tr("固定密码要同时有字母和数字", "Use both letters and digits"),
        }
    }
}

/// 被控端保存的核对依据，不含原文。
#[derive(Clone, PartialEq, Eq)]
pub struct Verifier {
    pub kind: SecretKind,
    pub salt: [u8; SALT_BYTES],
    pub key: [u8; KEY_BYTES],
}

impl Verifier {
    /// 用新的随机盐计算核对依据。
    pub fn create(kind: SecretKind, text: &str) -> Result<Verifier> {
        let normalized = kind.normalize(text).ok_or_else(|| anyhow!("secret has an unsupported format"))?;
        let mut salt = [0u8; SALT_BYTES];
        fill_random(&mut salt)?;
        Ok(Verifier { kind, salt, key: derive_key(&normalized, &salt)? })
    }
}

/// 计算 Argon2id 结果。
pub fn derive_key(normalized: &str, salt: &[u8; SALT_BYTES]) -> Result<[u8; KEY_BYTES]> {
    let params = Params::new(MEMORY_KIB, PASSES, LANES, Some(KEY_BYTES)).map_err(|error| anyhow!("argon2: {error}"))?;
    let hasher = Argon2::new(Algorithm::Argon2id, Version::V0x13, params);
    let mut key = [0u8; KEY_BYTES];
    hasher.hash_password_into(normalized.as_bytes(), salt, &mut key).map_err(|error| anyhow!("argon2: {error}"))?;
    Ok(key)
}

/// 生成 8 位验证码。
pub fn create_code() -> Result<String> {
    create_text(CODE_ALPHABET, CODE_LENGTH)
}

/// 生成 10 位随机固定密码。
pub fn create_password() -> Result<String> {
    create_text(PASSWORD_ALPHABET, NEW_PASSWORD_LENGTH)
}

/// 校验固定密码，通过时返回去掉首尾空白的原文。
pub fn check_password(typed: &str) -> Result<&str, PasswordProblem> {
    let password = typed.trim();
    if password.len() < MIN_PASSWORD_LENGTH {
        return Err(PasswordProblem::TooShort);
    }
    if password.len() > MAX_PASSWORD_LENGTH {
        return Err(PasswordProblem::TooLong);
    }
    if !password.bytes().all(|byte| byte.is_ascii_graphic()) {
        return Err(PasswordProblem::BadCharacter);
    }
    if !has_letter_and_digit(password) {
        return Err(PasswordProblem::NeedsLetterAndDigit);
    }
    Ok(password)
}

/// 去掉空格和连字符并转成大写，不是 8 位有效字符时返回 None。
fn normalize_code(typed: &str) -> Option<String> {
    let mut code = String::with_capacity(CODE_LENGTH);
    for character in typed.chars() {
        if character.is_whitespace() || character == '-' {
            continue;
        }
        let upper = character.to_ascii_uppercase();
        if !upper.is_ascii() || !CODE_ALPHABET.contains(&(upper as u8)) {
            return None;
        }
        code.push(upper);
    }
    (code.len() == CODE_LENGTH).then_some(code)
}

fn has_letter_and_digit(text: &str) -> bool {
    text.bytes().any(|byte| byte.is_ascii_alphabetic()) && text.bytes().any(|byte| byte.is_ascii_digit())
}

/// 反复生成，直到同时有字母和数字。
fn create_text(alphabet: &[u8; 32], length: usize) -> Result<String> {
    loop {
        let mut random = vec![0u8; length];
        fill_random(&mut random)?;
        let mut text = String::with_capacity(length);
        for byte in random {
            text.push(char::from(alphabet[usize::from(byte & 31)]));
        }
        if has_letter_and_digit(&text) {
            return Ok(text);
        }
    }
}

fn fill_random(target: &mut [u8]) -> Result<()> {
    getrandom::fill(target).map_err(|error| anyhow!("random: {error}"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn created_secrets_match_their_own_format() {
        for _ in 0..200 {
            let code = create_code().unwrap();
            assert_eq!(SecretKind::Code.normalize(&code).as_deref(), Some(code.as_str()));
            assert!(has_letter_and_digit(&code));
            let password = create_password().unwrap();
            assert_eq!(password.len(), NEW_PASSWORD_LENGTH);
            assert_eq!(check_password(&password), Ok(password.as_str()));
        }
    }

    #[test]
    fn codes_ignore_case_spaces_and_hyphens() {
        assert_eq!(SecretKind::Code.normalize(" abcd-2345 ").as_deref(), Some("ABCD2345"));
        assert_eq!(SecretKind::Code.normalize("ABCD 2345").as_deref(), Some("ABCD2345"));
        for wrong in ["", "ABCD234", "ABCD23456", "ABCD234O", "ABCD2341", "验证码ABCD2345"] {
            assert_eq!(SecretKind::Code.normalize(wrong), None, "{wrong}");
        }
    }

    #[test]
    fn passwords_need_letters_and_digits() {
        assert_eq!(check_password(" Abcd1234 "), Ok("Abcd1234"));
        assert_eq!(check_password("abc1234"), Err(PasswordProblem::TooShort));
        assert_eq!(check_password("abcdefgh"), Err(PasswordProblem::NeedsLetterAndDigit));
        assert_eq!(check_password("12345678"), Err(PasswordProblem::NeedsLetterAndDigit));
        assert_eq!(check_password("abcd 1234"), Err(PasswordProblem::BadCharacter));
        assert_eq!(check_password("密码密码1234a"), Err(PasswordProblem::BadCharacter));
        assert_eq!(check_password(&"a1".repeat(33)), Err(PasswordProblem::TooLong));
    }

    #[test]
    fn each_verifier_has_its_own_salt() {
        let first = Verifier::create(SecretKind::Password, "Abcd1234").unwrap();
        let second = Verifier::create(SecretKind::Password, "Abcd1234").unwrap();
        assert_ne!(first.salt, second.salt);
        assert_ne!(first.key, second.key);
        assert_eq!(derive_key("Abcd1234", &first.salt).unwrap(), first.key);
    }
}
