/*!
 * 两端用 SPAKE2 核对验证码或固定密码，过程中不发送原文和 Argon2id 结果
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use anyhow::{Context, Result, ensure};
use serde::{Deserialize, Serialize, de::DeserializeOwned};
use spake2::{Ed25519Group, Identity, Password, Spake2};
use tokio::io::{AsyncRead, AsyncReadExt, AsyncWrite, AsyncWriteExt};

use super::secret::{KEY_BYTES, SALT_BYTES, SecretKind, Verifier, derive_key};

pub const ALPN: &[u8] = b"desklink/assist/1";
const MAX_FRAME: usize = 8 * 1024;
const GUEST_CONTEXT: &str = "desklink assist 1: guest knows the secret";
const HOST_CONTEXT: &str = "desklink assist 1: host knows the secret";

/// 控制端发出的第一条消息。
#[derive(Serialize, Deserialize)]
pub struct Knock {
    /// 用临时密钥拨号时，证明自己是哪台设备
    pub proof: String,
    pub name: String,
    pub platform: u8,
}

/// 被控端的答复：能不能核对，以及每种密码的盐和 SPAKE2 消息。
#[derive(Serialize, Deserialize)]
pub struct Invitation {
    pub state: HostState,
    /// 暂停时还要等多少秒
    pub wait_secs: u64,
    pub offers: Vec<Offer>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum HostState {
    /// 可以核对
    Ready,
    /// 允许协助和固定密码都没有打开
    Off,
    /// 连续输错太多次，暂停核对
    Paused,
}

#[derive(Serialize, Deserialize)]
pub struct Offer {
    pub kind: SecretKind,
    pub salt: [u8; SALT_BYTES],
    pub message: Vec<u8>,
}

/// 控制端对一条 `Offer` 的回答。
#[derive(Serialize, Deserialize)]
pub struct Answer {
    pub kind: SecretKind,
    pub message: Vec<u8>,
    pub confirm: [u8; KEY_BYTES],
}

/// 被控端的核对结果，`host_info` 由 `confirm` 证明没有被改过。
#[derive(Serialize, Deserialize)]
pub struct Verdict {
    pub accepted: Option<Accepted>,
    pub tries_left: u32,
    pub wait_secs: u64,
}

#[derive(Serialize, Deserialize)]
pub struct Accepted {
    pub kind: SecretKind,
    pub host_info: String,
    pub confirm: [u8; KEY_BYTES],
}

/// 核对双方的设备公钥，写进计算过程，防止中间的人转发消息。
#[derive(Clone, Copy)]
pub struct Parties {
    pub guest: [u8; 32],
    pub host: [u8; 32],
}

impl Parties {
    fn identities(&self) -> (Identity, Identity) {
        (Identity::new(&self.guest), Identity::new(&self.host))
    }
}

/// 被控端一次核对的中间状态，只能用一次。
pub struct HostExchange {
    runs: Vec<(SecretKind, Spake2<Ed25519Group>)>,
}

/// 核对通过后双方共有的密钥。
pub struct SharedKey {
    pub kind: SecretKind,
    key: [u8; KEY_BYTES],
}

impl HostExchange {
    pub fn start(verifiers: &[Verifier], parties: &Parties) -> (HostExchange, Vec<Offer>) {
        let (guest, host) = parties.identities();
        let mut runs = Vec::new();
        let mut offers = Vec::new();
        for verifier in verifiers {
            let (run, message) = Spake2::<Ed25519Group>::start_b(&Password::new(verifier.key), &guest, &host);
            runs.push((verifier.kind, run));
            offers.push(Offer { kind: verifier.kind, salt: verifier.salt, message });
        }
        (HostExchange { runs }, offers)
    }

    /// 检查控制端的回答，有一种对上就通过；每种只看第一条回答。
    pub fn check(self, answers: &[Answer]) -> Option<SharedKey> {
        for (kind, run) in self.runs {
            let Some(answer) = answers.iter().find(|answer| answer.kind == kind) else { continue };
            let Some(key) = finish(run, &answer.message) else { continue };
            // blake3::Hash 的比较耗时与内容无关。
            if confirmation(GUEST_CONTEXT, &key, b"") == blake3::Hash::from(answer.confirm) {
                return Some(SharedKey { kind, key });
            }
        }
        None
    }
}

impl SharedKey {
    /// 组装通过的结果，并证明被控端也知道密码。
    pub fn accept(&self, host_info: String) -> Accepted {
        let confirm = *confirmation(HOST_CONTEXT, &self.key, host_info.as_bytes()).as_bytes();
        Accepted { kind: self.kind, host_info, confirm }
    }
}

/// 控制端一次核对的中间状态。
pub struct GuestExchange {
    keys: Vec<SharedKey>,
}

impl GuestExchange {
    /// 用输入的文字回答每一种格式相符的 `Offer`；一种都不符时返回 None。
    pub fn answer(offers: &[Offer], typed: &str, parties: &Parties) -> Result<Option<(GuestExchange, Vec<Answer>)>> {
        let (guest, host) = parties.identities();
        let mut keys = Vec::new();
        let mut answers = Vec::new();
        for kind in SecretKind::ALL {
            // 每种只回答一条，避免冒充的被控端一次猜很多个密码。
            let Some(offer) = offers.iter().find(|offer| offer.kind == kind) else { continue };
            let Some(normalized) = kind.normalize(typed) else { continue };
            let secret = derive_key(&normalized, &offer.salt)?;
            let (run, message) = Spake2::<Ed25519Group>::start_a(&Password::new(secret), &guest, &host);
            let key = finish(run, &offer.message).context("the host sent a bad message")?;
            let confirm = *confirmation(GUEST_CONTEXT, &key, b"").as_bytes();
            answers.push(Answer { kind, message, confirm });
            keys.push(SharedKey { kind, key });
        }
        Ok((!answers.is_empty()).then_some((GuestExchange { keys }, answers)))
    }

    /// 核验被控端也知道同一个密码，冒充的被控端过不了这一步。
    pub fn is_genuine(&self, accepted: &Accepted) -> bool {
        self.keys.iter().find(|shared| shared.kind == accepted.kind).is_some_and(|shared| {
            confirmation(HOST_CONTEXT, &shared.key, accepted.host_info.as_bytes())
                == blake3::Hash::from(accepted.confirm)
        })
    }
}

fn finish(run: Spake2<Ed25519Group>, message: &[u8]) -> Option<[u8; KEY_BYTES]> {
    run.finish(message).ok()?.try_into().ok()
}

fn confirmation(context: &str, key: &[u8; KEY_BYTES], content: &[u8]) -> blake3::Hash {
    blake3::keyed_hash(&blake3::derive_key(context, key), content)
}

/// 写入一条带两字节长度的 JSON 消息。
pub async fn write_frame(stream: &mut (impl AsyncWrite + Unpin), message: &impl Serialize) -> Result<()> {
    let body = serde_json::to_vec(message)?;
    ensure!(body.len() <= MAX_FRAME, "message too long");
    stream.write_all(&(body.len() as u16).to_be_bytes()).await?;
    stream.write_all(&body).await?;
    Ok(())
}

/// 读取一条带两字节长度的 JSON 消息。
pub async fn read_frame<T: DeserializeOwned>(stream: &mut (impl AsyncRead + Unpin)) -> Result<T> {
    let mut length = [0u8; 2];
    stream.read_exact(&mut length).await?;
    let length = usize::from(u16::from_be_bytes(length));
    ensure!(length <= MAX_FRAME, "message too long");
    let mut body = vec![0u8; length];
    stream.read_exact(&mut body).await?;
    Ok(serde_json::from_slice(&body)?)
}

#[cfg(test)]
mod tests {
    use super::*;

    const PARTIES: Parties = Parties { guest: [1; 32], host: [2; 32] };

    fn verifiers() -> Vec<Verifier> {
        vec![
            Verifier::create(SecretKind::Code, "ABCD2345").unwrap(),
            Verifier::create(SecretKind::Password, "Home-pass1").unwrap(),
        ]
    }

    /// 完整核对一次，返回通过的类型。
    fn run(typed: &str) -> Option<SecretKind> {
        let (host, offers) = HostExchange::start(&verifiers(), &PARTIES);
        let (guest, answers) = GuestExchange::answer(&offers, typed, &PARTIES).unwrap()?;
        let shared = host.check(&answers)?;
        let accepted = shared.accept("{}".into());
        assert!(guest.is_genuine(&accepted));
        Some(shared.kind)
    }

    #[test]
    fn only_the_right_secret_passes() {
        assert_eq!(run("abcd 2345"), Some(SecretKind::Code));
        assert_eq!(run("Home-pass1"), Some(SecretKind::Password));
        assert_eq!(run("ABCD2346"), None);
        assert_eq!(run("home-pass1"), None);
        assert_eq!(run("短"), None);
    }

    #[test]
    fn relayed_messages_do_not_pass() {
        let (host, offers) = HostExchange::start(&verifiers(), &PARTIES);
        // 控制端以为自己连的是 [9; 32]，它把消息转发给真正的被控端。
        let seen_by_guest = Parties { host: [9; 32], ..PARTIES };
        let (_, answers) = GuestExchange::answer(&offers, "ABCD2345", &seen_by_guest).unwrap().unwrap();
        assert!(host.check(&answers).is_none());
    }

    #[test]
    fn a_fake_host_is_noticed() {
        let fake = vec![Verifier::create(SecretKind::Code, "WXYZ6789").unwrap()];
        let (host, offers) = HostExchange::start(&fake, &PARTIES);
        let (guest, answers) = GuestExchange::answer(&offers, "ABCD2345", &PARTIES).unwrap().unwrap();
        assert!(host.check(&answers).is_none());
        let made_up = Accepted { kind: SecretKind::Code, host_info: "{}".into(), confirm: [0; KEY_BYTES] };
        assert!(!guest.is_genuine(&made_up));
        let real = SharedKey { kind: SecretKind::Code, key: guest.keys[0].key };
        let mut altered = real.accept("{}".into());
        assert!(guest.is_genuine(&altered));
        altered.host_info = "{\"device\":\"other\"}".into();
        assert!(!guest.is_genuine(&altered));
    }

    #[test]
    fn each_kind_is_answered_once() {
        let mut many = verifiers();
        for _ in 0..5 {
            many.extend(verifiers());
        }
        let (_, offers) = HostExchange::start(&many, &PARTIES);
        // 这段文字同时符合验证码和固定密码的格式。
        let (_, answers) = GuestExchange::answer(&offers, "ABCD2345", &PARTIES).unwrap().unwrap();
        assert_eq!(answers.len(), 2);
    }

    #[tokio::test]
    async fn frames_have_a_size_limit() {
        let (mut near, mut far) = tokio::io::duplex(64 * 1024);
        write_frame(&mut near, &Knock { proof: String::new(), name: "Mac".into(), platform: 3 }).await.unwrap();
        assert_eq!(read_frame::<Knock>(&mut far).await.unwrap().name, "Mac");
        assert!(
            write_frame(&mut near, &Knock { proof: String::new(), name: "a".repeat(MAX_FRAME), platform: 3 })
                .await
                .is_err()
        );
        near.write_all(&u16::MAX.to_be_bytes()).await.unwrap();
        assert!(read_frame::<Knock>(&mut far).await.is_err());
    }
}
