/*!
 * 在两个真实节点之间测试验证码、固定密码和临时许可
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use iroh::{EndpointAddr, endpoint::presets::Minimal};

use super::handoff_tests::temp_dir;
use super::hosting::{Access, admit_inner, end_use};
use super::*;

const WAIT: Duration = Duration::from_secs(20);

/// 一台被控电脑和一台控制电脑，默认只用本机网络。
struct Pair {
    runtime: tokio::runtime::Runtime,
    folder: PathBuf,
    host: Node,
    guest: Node,
}

impl Pair {
    fn start(name: &str) -> Pair {
        Pair::start_with(name, false)
    }

    fn start_with(name: &str, has_public_relays: bool) -> Pair {
        let folder = temp_dir(name);
        let runtime = tokio::runtime::Builder::new_multi_thread().enable_all().build().unwrap();
        let start = |role: &str| {
            let home = folder.join(role);
            std::fs::create_dir_all(&home).unwrap();
            let public = has_public_relays as u8;
            let settings = format!("name={role}\npublic_relays={public}\nlan_visible=0\n");
            std::fs::write(home.join("settings.txt"), settings).unwrap();
            let mut options = test_options();
            options.key = home.join("device.key");
            options.lan = false;
            runtime.block_on(Node::start(options)).unwrap()
        };
        let (host, guest) = (start("host"), start("guest"));
        Pair { runtime, folder, host, guest }
    }

    /// 等到有验证码可用并返回，`not` 是要排除的旧验证码。
    fn code(&self, not: &str) -> String {
        let started = Instant::now();
        loop {
            let code = assist_field(&self.host, 2);
            if !code.is_empty() && code != not {
                return code;
            }
            assert!(started.elapsed() < WAIT, "no new verification code");
            std::thread::sleep(Duration::from_millis(50));
        }
    }

    fn visit(&self, secret: &str) -> Result<String, String> {
        let address = answer(&self.host, "share-address").unwrap();
        answer(&self.guest, &format!("visit\t{address}\t{secret}"))
    }

    /// 以 `device` 的身份申请控制，返回名额或关闭码。
    fn admit(&self, device: EndpointId) -> Result<Arc<std::sync::atomic::AtomicBool>, u32> {
        self.runtime.block_on(async {
            let bind = || Endpoint::builder(Minimal).relay_mode(iroh::RelayMode::Disabled);
            let server = bind().alpns(vec![b"test".to_vec()]).bind_addr("127.0.0.1:0").unwrap().bind().await.unwrap();
            let client = bind().bind().await.unwrap();
            let address = EndpointAddr::new(server.id()).with_ip_addr(server.bound_sockets()[0]);
            let (_outgoing, incoming) =
                tokio::join!(client.connect(address, b"test"), async { server.accept().await.unwrap().await });
            let connection = incoming.unwrap();
            let admitted = admit_inner(&self.host.sh, device, &connection, Access::Desktop, true).await;
            admitted.map(|(_, _, token, _)| token)
        })
    }

    fn stop(self) {
        self.runtime.block_on(async {
            self.guest.stop().await;
            self.host.stop().await;
        });
        self.runtime.shutdown_timeout(Duration::from_secs(1));
        std::fs::remove_dir_all(self.folder).unwrap();
    }
}

fn answer(node: &Node, request: &str) -> Result<String, String> {
    let reply = node.request(request);
    match reply.split_once('\t') {
        Some(("ok", rest)) => Ok(rest.trim_end().to_owned()),
        Some(("err", rest)) => Err(rest.trim_end().to_owned()),
        _ => panic!("{request}: unexpected answer {reply:?}"),
    }
}

/// 读取界面数据里 `assist` 一行的第 `index` 列。
fn assist_field(node: &Node, index: usize) -> String {
    let snapshot = node.request("peek");
    let line = snapshot.lines().find(|line| line.trim_start_matches("ok\t").starts_with("assist\t")).unwrap();
    line.trim_start_matches("ok\t").split('\t').nth(index).unwrap().to_owned()
}

/// 模拟控制端用 `reason` 关闭会话。
fn closed_by_viewer(reason: &'static [u8]) -> iroh::endpoint::ConnectionError {
    iroh::endpoint::ConnectionError::ApplicationClosed(iroh::endpoint::ApplicationClose {
        error_code: 0u32.into(),
        reason: reason.into(),
    })
}

/// 两台电脑只凭设备 ID 经公共节点找到对方，需要能访问外网，所以不在平时运行。
#[test]
#[ignore = "needs the public relays"]
fn a_device_id_finds_the_host_over_the_public_relays() {
    let pair = Pair::start_with("assist-find-id", true);
    let started = Instant::now();
    let id = loop {
        let id = assist_field(&pair.host, 3);
        if !id.is_empty() {
            break id;
        }
        assert!(started.elapsed() < WAIT, "the host has no device ID");
        std::thread::sleep(Duration::from_millis(100));
    };
    println!("device ID after {} ms", started.elapsed().as_millis());
    let code = pair.code("");
    for round in 1..=3 {
        let asked = Instant::now();
        let entered = answer(&pair.guest, &format!("visit\t{id}\t{code}")).unwrap();
        assert_eq!(entered, format!("{}\tcode\thost", pair.host.sh.me));
        println!("round {round}: entered after {} ms", asked.elapsed().as_millis());
    }
    let wrong = if code.starts_with('A') { code.replacen('A', "B", 1) } else { format!("A{}", &code[1..]) };
    assert!(answer(&pair.guest, &format!("visit\t{id}\t{wrong}")).is_err());
    pair.stop();
}

#[test]
fn a_code_lets_one_assistance_in_and_then_changes() {
    let pair = Pair::start("assist-code");
    let guest = pair.guest.sh.me;
    assert_eq!(pair.admit(guest).err(), Some(proto::CLOSE_NEED_SECRET));
    assert!(pair.host.sh.st.lock().unwrap().asking.is_none(), "nobody is asked");

    let code = pair.code("");
    let wrong = if code.starts_with('A') { code.replacen('A', "B", 1) } else { format!("A{}", &code[1..]) };
    assert!(pair.visit(&wrong).unwrap_err().contains('4'));
    assert_eq!(pair.admit(guest).err(), Some(proto::CLOSE_NEED_SECRET));

    let entered = pair.visit(&code.to_lowercase()).unwrap();
    assert_eq!(entered, format!("{}\tcode\thost", pair.host.sh.me));
    // 别的设备不能借用这次许可。
    assert_eq!(pair.admit(SecretKey::generate().public()).err(), Some(proto::CLOSE_NEED_SECRET));

    // 断线后可以重连，验证码不变。
    let token = pair.admit(guest).unwrap();
    end_use(&mut pair.host.sh.st.lock().unwrap(), &token, false);
    pair.host.sh.finish_visit(guest, Some(&iroh::endpoint::ConnectionError::TimedOut));
    let token = pair.admit(guest).unwrap();
    end_use(&mut pair.host.sh.st.lock().unwrap(), &token, false);
    pair.host.sh.finish_visit(guest, Some(&closed_by_viewer(b"route")));
    let token = pair.admit(guest).unwrap();
    assert_eq!(assist_field(&pair.host, 2), code);

    // 控制端离开后许可和验证码都失效。
    end_use(&mut pair.host.sh.st.lock().unwrap(), &token, false);
    pair.host.sh.finish_visit(guest, Some(&closed_by_viewer(b"bye")));
    assert_eq!(pair.admit(guest).err(), Some(proto::CLOSE_NEED_SECRET));
    pair.code(&code);
    assert!(pair.visit(&code).is_err());
    pair.stop();
}

#[test]
fn too_many_wrong_tries_pause_codes_but_not_own_devices() {
    let pair = Pair::start("assist-pause");
    let code = pair.code("");
    let wrong = if code == "AAAA2222" { "AAAA3333" } else { "AAAA2222" };
    for _ in 0..5 {
        assert!(pair.visit(wrong).is_err());
    }
    assert!(assist_field(&pair.host, 6).parse::<u64>().unwrap() > 500);
    assert!(pair.visit(&code).unwrap_err().contains("10"), "the right code has to wait too");
    let own = SecretKey::generate().public();
    pair.host.sh.st.lock().unwrap().store.add(own).auto_accept = true;
    assert!(pair.admit(own).is_ok());
    pair.stop();
}

#[test]
fn a_code_does_not_forget_wrong_passwords() {
    let pair = Pair::start("assist-code-reset");
    let pause = || assist_field(&pair.host, 6).parse::<u64>().unwrap();
    answer(&pair.host, "save-password\tFirst-pass1").unwrap();
    let wrong_tries = |count: u32| (0..count).for_each(|_| assert!(pair.visit("Wrong-pass1").is_err()));
    wrong_tries(4);
    pair.visit("First-pass1").unwrap();
    wrong_tries(4);
    assert_eq!(pause(), 0, "the right password starts over");
    pair.visit(&pair.code("")).unwrap();
    wrong_tries(1);
    assert!(pause() > 500);
    pair.stop();
}

#[test]
fn a_changed_or_disabled_password_stops_working_at_once() {
    use std::sync::atomic::Ordering;

    let pair = Pair::start("assist-password");
    let guest = pair.guest.sh.me;
    assert!(answer(&pair.host, "set\tallow-password\t1").is_err(), "there is no password yet");
    assert!(answer(&pair.host, "save-password\tshort1").is_err());
    assert!(pair.visit("First-pass1").is_err());

    answer(&pair.host, "save-password\tFirst-pass1").unwrap();
    assert_eq!(pair.visit("First-pass1").unwrap(), format!("{}\tpassword\thost", pair.host.sh.me));
    let token = pair.admit(guest).unwrap();
    // 换验证码不影响用密码进来的控制。
    let code = pair.code("");
    answer(&pair.host, "renew-code").unwrap();
    pair.code(&code);
    assert!(!token.load(Ordering::SeqCst));

    answer(&pair.host, "save-password\tSecond-pass2").unwrap();
    assert!(token.load(Ordering::SeqCst), "the running control ends");
    assert_eq!(pair.admit(guest).err(), Some(proto::CLOSE_NEED_SECRET));
    assert!(pair.visit("First-pass1").is_err());
    pair.visit("Second-pass2").unwrap();
    let token = pair.admit(guest).unwrap();

    answer(&pair.host, "set\tallow-password\t0").unwrap();
    assert!(token.load(Ordering::SeqCst));
    assert!(pair.visit("Second-pass2").is_err());
    let saved = std::fs::read_to_string(pair.folder.join("host/assist-password.json")).unwrap();
    assert!(!saved.contains("Second-pass2"));
    pair.stop();
}

/// 防窥只对自己的设备和用固定密码进来的控制生效。
#[cfg(win_mac_desktop)]
#[test]
fn the_privacy_screen_is_only_for_own_devices_and_the_password() {
    let pair = Pair::start("assist-privacy");
    let guest = pair.guest.sh.me;
    let is_covered = |device: EndpointId, is_own: bool| {
        super::hosting::covers_screens(&pair.host.sh.st.lock().unwrap(), &device, is_own)
    };
    let own = SecretKey::generate().public();
    assert!(!is_covered(own, true), "off until it is turned on here");
    answer(&pair.host, "set\tprivacy-screen\t1").unwrap();
    assert!(is_covered(own, true));
    assert!(!is_covered(own, false), "someone at this computer approves such a request");

    pair.visit(&pair.code("")).unwrap();
    assert!(!is_covered(guest, false), "whoever is being helped has to see the screen");
    answer(&pair.host, "save-password\tFirst-pass1").unwrap();
    pair.visit("First-pass1").unwrap();
    assert!(is_covered(guest, false));

    answer(&pair.host, "set\tprivacy-screen\t0").unwrap();
    assert!(!is_covered(own, true) && !is_covered(guest, false));
    let saved = std::fs::read_to_string(pair.folder.join("host/settings.txt")).unwrap();
    assert!(saved.contains("privacy_screen=0"));
    pair.stop();
}

#[test]
fn turning_assistance_off_ends_visits_by_code() {
    let pair = Pair::start("assist-off");
    let guest = pair.guest.sh.me;
    pair.visit(&pair.code("")).unwrap();
    let token = pair.admit(guest).unwrap();
    answer(&pair.host, "set\tallow-assist\t0").unwrap();
    assert!(token.load(std::sync::atomic::Ordering::SeqCst));
    assert_eq!(assist_field(&pair.host, 2), "");
    assert_eq!(pair.admit(guest).err(), Some(proto::CLOSE_NEED_SECRET));
    assert!(pair.visit("ABCD2345").is_err());

    // 不允许被控时，固定密码也不能用。
    answer(&pair.host, "save-password\tFirst-pass1").unwrap();
    answer(&pair.host, "set\tallow-control\t0").unwrap();
    assert!(pair.visit("First-pass1").is_err());
    pair.stop();
}
