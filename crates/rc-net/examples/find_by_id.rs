/*!
 * 试验只凭 9 位设备 ID 能不能经公共节点找到一台电脑
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::time::{Duration, Instant};

use iroh::{
    Endpoint, EndpointAddr, RelayMap, RelayMode, RelayUrl, SecretKey, TransportAddr,
    endpoint::{Builder, presets},
};
use rc_net::net::public_relays;

const TRIAL_ALPN: &[u8] = b"desklink/find-trial/1";
const DIAL_LIMIT: Duration = Duration::from_secs(20);
const DIALS_PER_RELAY: usize = 20;
/// 相邻两次拨号的间隔，避免触发公共节点的限速。
const DIAL_PAUSE: Duration = Duration::from_secs(1);

/// 建一个只走中转的端点，排除本机直连对结果的影响。
fn relay_only(relays: &[RelayUrl]) -> Builder {
    Endpoint::builder(presets::Minimal)
        .relay_mode(RelayMode::Custom(RelayMap::from_iter(relays.iter().cloned())))
        .clear_ip_transports()
}

/// 用一次全新的端点拨号，返回成功时的耗时。
async fn dial(target: EndpointAddr, relays: &[RelayUrl]) -> anyhow::Result<Duration> {
    let started = Instant::now();
    let caller = relay_only(relays).bind().await?;
    let result = tokio::time::timeout(DIAL_LIMIT, caller.connect(target, TRIAL_ALPN)).await;
    let elapsed = started.elapsed();
    let _ = tokio::time::timeout(Duration::from_secs(2), caller.close()).await;
    result??.close(0u32.into(), b"done");
    Ok(elapsed)
}

/// 对一组公共节点各拨 `DIALS_PER_RELAY` 次并打印结果。
async fn run_group(label: &str, relays: &[RelayUrl]) -> anyhow::Result<()> {
    let secret = SecretKey::generate();
    let host = relay_only(relays).secret_key(secret).alpns(vec![TRIAL_ALPN.to_vec()]).bind().await?;
    let started = Instant::now();
    let is_online = tokio::time::timeout(DIAL_LIMIT, host.online()).await.is_ok();
    println!("{label}: 被找的一端 {} 毫秒后登记，成功 {is_online}", started.elapsed().as_millis());
    let answering = host.clone();
    let accept = tokio::spawn(async move {
        while let Some(incoming) = answering.accept().await {
            tokio::spawn(async move {
                if let Ok(connection) = incoming.await {
                    connection.closed().await;
                }
            });
        }
    });
    let target = EndpointAddr::from_parts(host.id(), relays.iter().cloned().map(TransportAddr::Relay));
    let mut times = Vec::new();
    for attempt in 1..=DIALS_PER_RELAY {
        match dial(target.clone(), relays).await {
            Ok(elapsed) => times.push(elapsed.as_millis()),
            Err(error) => println!("{label}: 第 {attempt} 次失败：{error:#}"),
        }
        tokio::time::sleep(DIAL_PAUSE).await;
    }
    accept.abort();
    let _ = tokio::time::timeout(Duration::from_secs(2), host.close()).await;
    times.sort_unstable();
    let middle = times.get(times.len() / 2).copied().unwrap_or_default();
    let longest = times.last().copied().unwrap_or_default();
    println!("{label}: 成功 {}/{DIALS_PER_RELAY}，中位 {middle} 毫秒，最长 {longest} 毫秒", times.len());
    Ok(())
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let all = public_relays();
    let mut groups: Vec<(String, Vec<RelayUrl>)> = Vec::new();
    for relay in &all {
        groups.push((relay.to_string(), vec![relay.clone()]));
    }
    groups.push(("四个节点一起".into(), all));
    let mut running = Vec::new();
    for (label, relays) in groups {
        running.push(tokio::spawn(async move { run_group(&label, &relays).await }));
    }
    for group in running {
        group.await??;
    }
    Ok(())
}
