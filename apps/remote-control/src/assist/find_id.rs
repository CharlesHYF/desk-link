/*!
 * 由设备公钥算出 9 位设备 ID，再由 ID 算出公共节点上的登记地址
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use iroh::{EndpointId, SecretKey};

const FIRST_ID: u32 = 100_000_000;
const ID_COUNT: u64 = 900_000_000;
const ID_DIGITS: usize = 9;
const ID_CONTEXT: &str = "desklink 2026-12-23 device id";
const ADDRESS_CONTEXT: &str = "desklink 2026-12-23 address of a device id";

/// 9 位设备 ID，只用来找到电脑，不能证明对方是谁。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct FindId(u32);

impl FindId {
    /// 由设备公钥算出，同一台电脑永远相同。
    pub fn of_device(device: &EndpointId) -> FindId {
        let hash = blake3::derive_key(ID_CONTEXT, device.as_bytes());
        let mut head = [0u8; 8];
        head.copy_from_slice(&hash[..8]);
        FindId(FIRST_ID + (u64::from_le_bytes(head) % ID_COUNT) as u32)
    }

    /// 解析用户输入的 9 位数字，忽略空格和连字符。
    pub fn parse(typed: &str) -> Option<FindId> {
        let mut digits = String::with_capacity(ID_DIGITS);
        for character in typed.chars() {
            if character.is_whitespace() || character == '-' {
                continue;
            }
            if !character.is_ascii_digit() || digits.len() == ID_DIGITS {
                return None;
            }
            digits.push(character);
        }
        let number: u32 = digits.parse().ok()?;
        (number >= FIRST_ID).then_some(FindId(number))
    }

    /// 获取登记用的密钥，知道 ID 的人都能算出来，所以找到后还要核对密码。
    pub fn address_key(self) -> SecretKey {
        SecretKey::from_bytes(&blake3::derive_key(ADDRESS_CONTEXT, self.0.to_string().as_bytes()))
    }
}

impl std::fmt::Display for FindId {
    /// 每 3 位加一个空格，方便念和抄。
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(formatter, "{} {:03} {:03}", self.0 / 1_000_000, self.0 / 1000 % 1000, self.0 % 1000)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ids_have_nine_digits_and_never_change() {
        for seed in 0..=255u8 {
            let device = SecretKey::from_bytes(&[seed; 32]).public();
            let id = FindId::of_device(&device);
            assert_eq!(id, FindId::of_device(&device));
            assert_eq!(FindId::parse(&id.to_string()), Some(id));
            assert!((FIRST_ID..=999_999_999).contains(&id.0));
        }
        // 算法改变会让所有电脑的 ID 失效，这里固定一个结果。
        let device = SecretKey::from_bytes(&[7; 32]).public();
        assert_eq!(FindId::of_device(&device).to_string(), "493 327 013");
    }

    #[test]
    fn typed_ids_are_checked() {
        assert_eq!(FindId::parse("123-456 789"), Some(FindId(123_456_789)));
        for wrong in ["", "12345678", "1234567890", "012345678", "12345678a", "一二三"] {
            assert_eq!(FindId::parse(wrong), None, "{wrong}");
        }
    }

    #[test]
    fn addresses_differ_between_ids() {
        let first = FindId(123_456_789).address_key().public();
        assert_eq!(first, FindId(123_456_789).address_key().public());
        assert_ne!(first, FindId(123_456_780).address_key().public());
    }
}
