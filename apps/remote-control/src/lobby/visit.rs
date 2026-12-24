/*!
 * 首页发起的一次远程协助连接：记录进行中的编号和结果
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use iroh::EndpointId;

use crate::assist::WRONG_SECRET;

/// 要连哪台电脑，用什么密码。
#[derive(Clone, Debug)]
pub struct VisitRequest {
    /// 设备公钥、rc1 地址、设备 ID 或整段分享文字
    pub target: String,
    /// 用户输入的验证码或固定密码，为空时使用记住的密码
    pub typed: Option<String>,
    /// 目标是最近连接里的电脑时填写，用来读取记住的密码
    pub device: Option<EndpointId>,
    /// 用固定密码连上后是否记住它
    pub should_remember: bool,
}

/// 核对通过后得到的对方信息。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Visited {
    pub device: EndpointId,
    pub name: String,
    pub is_password: bool,
}

/// 连接失败的原因。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct VisitFailure {
    pub text: String,
    /// 对方明确答复密码不对，记住的密码不能再用
    pub is_wrong_secret: bool,
}

impl VisitFailure {
    pub fn read(answer: &str) -> VisitFailure {
        let wrong = answer.strip_prefix(WRONG_SECRET);
        VisitFailure { text: wrong.unwrap_or(answer).to_owned(), is_wrong_secret: wrong.is_some() }
    }
}

/// 同一时间只有一次连接；取消后，旧连接的结果不再采用。
#[derive(Default)]
pub struct VisitSlot {
    number: u64,
    is_running: bool,
    result: Option<Result<Visited, VisitFailure>>,
}

impl VisitSlot {
    /// 开始一次新的连接，返回它的编号；已有连接在进行时返回 None。
    pub fn begin(&mut self) -> Option<u64> {
        if self.is_running {
            return None;
        }
        self.number += 1;
        self.is_running = true;
        self.result = None;
        Some(self.number)
    }

    /// 记录结果，编号不是当前这一次时忽略并返回 false。
    pub fn finish(&mut self, number: u64, result: Result<Visited, VisitFailure>) -> bool {
        if !self.is_current(number) {
            return false;
        }
        self.is_running = false;
        self.result = Some(result);
        true
    }

    pub fn is_current(&self, number: u64) -> bool {
        self.is_running && self.number == number
    }

    pub fn cancel(&mut self) {
        self.is_running = false;
        self.result = None;
    }

    pub fn is_running(&self) -> bool {
        self.is_running
    }

    /// 取出结果，只能取一次。
    pub fn take(&mut self) -> Option<Result<Visited, VisitFailure>> {
        self.result.take()
    }
}

/// 解析节点的回答 `<设备>\t<code|password>\t<名字>`。
pub fn parse_visited(answer: &str) -> Option<Visited> {
    let mut fields = answer.splitn(3, '\t');
    let device = fields.next()?.trim().parse().ok()?;
    let is_password = match fields.next()? {
        "password" => true,
        "code" => false,
        _ => return None,
    };
    Some(Visited { device, name: fields.next()?.trim().to_owned(), is_password })
}

#[cfg(test)]
mod tests {
    use iroh::SecretKey;

    use super::*;

    fn create_visited() -> Visited {
        Visited { device: SecretKey::from_bytes(&[1; 32]).public(), name: "Home PC".into(), is_password: true }
    }

    #[test]
    fn cancelled_visit_does_not_report_later() {
        let mut slot = VisitSlot::default();
        let first = slot.begin().unwrap();
        assert!(slot.begin().is_none());
        slot.cancel();
        assert!(!slot.is_running());
        let second = slot.begin().unwrap();
        assert!(!slot.finish(first, Ok(create_visited())));
        assert!(slot.is_running() && slot.take().is_none());
        let failure = VisitFailure::read("wrong-secret: 4 tries left");
        assert_eq!((failure.text.as_str(), failure.is_wrong_secret), ("4 tries left", true));
        assert!(slot.finish(second, Err(failure.clone())));
        assert_eq!(slot.take(), Some(Err(failure)));
        assert!(!VisitFailure::read("not online").is_wrong_secret);
        assert!(slot.take().is_none() && !slot.is_running());
    }

    #[test]
    fn answer_of_the_node_is_read() {
        let visited = create_visited();
        assert_eq!(parse_visited(&format!("{}\tpassword\tHome PC", visited.device)), Some(visited.clone()));
        assert_eq!(
            parse_visited(&format!("{}\tcode\tHome PC\n", visited.device)),
            Some(Visited { is_password: false, ..visited.clone() })
        );
        assert_eq!(parse_visited(&format!("{}\tother\tHome PC", visited.device)), None);
        assert_eq!(parse_visited("nobody\tcode\tHome PC"), None);
    }
}
