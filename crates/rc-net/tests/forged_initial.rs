/*!
 * 校验监听端收到伪造的首个 QUIC 数据包后仍能接受正常连接
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{net::SocketAddr, time::Duration};

use iroh::{Endpoint, EndpointAddr, RelayMode, TransportAddr, endpoint::presets::Minimal};
use rustls::{
    Side,
    crypto::ring::cipher_suite::TLS13_AES_128_GCM_SHA256,
    quic::{Keys, Version},
};
use tokio::net::UdpSocket;

const ALPN: &[u8] = b"rc-net-forged-initial";

/// QUIC 规定首个数据包所在的数据报不能小于 1200 字节。
const MIN_INITIAL_SIZE: usize = 1200;
const TAG_LEN: usize = 16;
const SAMPLE_LEN: usize = 16;
const DST_CID: [u8; 8] = [1; 8];
const SRC_CID: [u8; 8] = [2; 8];

/// 错误码为 PROTOCOL_VIOLATION、没有说明文字的 CONNECTION_CLOSE 帧。
const CONNECTION_CLOSE_FRAME: [u8; 4] = [0x1c, 0x0a, 0x00, 0x00];
const PING_FRAME: [u8; 1] = [0x01];

/// 长包头首字节里必须为 0 的两个保留位。
const RESERVED_BITS: u8 = 0x0c;

/// 组装一个加密正确的 Initial 包，`reserved_bits` 用来制造协议错误。
fn build_initial(number: u8, reserved_bits: u8, frames: &[u8], size: usize) -> Vec<u8> {
    let suite = TLS13_AES_128_GCM_SHA256.tls13().unwrap();
    let keys = Keys::initial(
        Version::V1,
        suite,
        suite.quic.unwrap(),
        &DST_CID,
        Side::Client,
    );

    let mut packet = vec![0xc0 | reserved_bits, 0, 0, 0, 1, DST_CID.len() as u8];
    packet.extend_from_slice(&DST_CID);
    packet.push(SRC_CID.len() as u8);
    packet.extend_from_slice(&SRC_CID);
    packet.push(0);
    let number_offset = packet.len() + 2;
    let remaining = (size - number_offset) as u16;
    packet.extend_from_slice(&(0x4000 | remaining).to_be_bytes());
    packet.push(number);

    let mut payload = frames.to_vec();
    payload.resize(size - packet.len() - TAG_LEN, 0);
    let tag = keys
        .local
        .packet
        .encrypt_in_place(u64::from(number), &packet, &mut payload)
        .unwrap();
    packet.extend_from_slice(&payload);
    packet.extend_from_slice(tag.as_ref());

    let sample_offset = number_offset + 4;
    let sample = packet[sample_offset..sample_offset + SAMPLE_LEN].to_vec();
    let (head, tail) = packet.split_at_mut(number_offset);
    keys.local
        .header
        .encrypt_in_place(&sample, &mut head[0], &mut tail[..1])
        .unwrap();
    packet
}

#[tokio::test]
async fn listener_survives_forged_initial_packets() {
    let host = Endpoint::builder(Minimal)
        .relay_mode(RelayMode::Disabled)
        .alpns(vec![ALPN.to_vec()])
        .clear_ip_transports()
        .bind_addr("127.0.0.1:0")
        .unwrap()
        .bind()
        .await
        .unwrap();
    let host_id = host.id();
    let addr: SocketAddr = host.bound_sockets()[0];
    let accepting = tokio::spawn(async move {
        while let Some(incoming) = host.accept().await {
            if let Ok(connection) = incoming.await {
                connection.closed().await;
            }
        }
    });

    // 第一个包让连接进入关闭流程，同一数据报里的第二个包再触发协议错误
    let half = MIN_INITIAL_SIZE / 2;
    let mut datagram = build_initial(0, 0, &CONNECTION_CLOSE_FRAME, half);
    datagram.extend(build_initial(
        1,
        RESERVED_BITS,
        &PING_FRAME,
        MIN_INITIAL_SIZE - half,
    ));
    let attacker = UdpSocket::bind("127.0.0.1:0").await.unwrap();
    attacker.send_to(&datagram, addr).await.unwrap();
    tokio::time::sleep(Duration::from_millis(300)).await;
    assert!(!accepting.is_finished(), "监听任务已经退出");

    let client = Endpoint::builder(Minimal)
        .relay_mode(RelayMode::Disabled)
        .bind()
        .await
        .unwrap();
    let target = EndpointAddr::from_parts(host_id, [TransportAddr::Ip(addr)]);
    let connected =
        tokio::time::timeout(Duration::from_secs(5), client.connect(target, ALPN)).await;
    assert!(
        matches!(connected, Ok(Ok(_))),
        "伪造数据包之后无法再连接：{connected:?}"
    );
}
