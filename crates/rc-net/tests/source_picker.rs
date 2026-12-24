/*!
 * 检查 QUIC 数据和公网地址查询在发送前都会询问来源地址
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    net::{IpAddr, SocketAddr, SocketAddrV4},
    sync::Mutex,
    time::Duration,
};

use iroh::{
    Endpoint, EndpointAddr, TransportAddr,
    endpoint::{presets, set_source_picker},
};
use tokio::{net::UdpSocket, time::timeout};

const ALPN: &[u8] = b"rc/source-picker-test";
const LIMIT: Duration = Duration::from_secs(5);

static ASKED: Mutex<Vec<SocketAddr>> = Mutex::new(Vec::new());

fn record(destination: SocketAddr, source: Option<IpAddr>) -> Option<IpAddr> {
    ASKED.lock().unwrap().push(destination);
    source
}

fn was_asked(destination: SocketAddr) -> bool {
    ASKED.lock().unwrap().contains(&destination)
}

async fn local_endpoint() -> Endpoint {
    Endpoint::builder(presets::Minimal)
        .relay_mode(iroh::RelayMode::Disabled)
        .alpns(vec![ALPN.to_vec()])
        .clear_ip_transports()
        .bind_addr("127.0.0.1:0")
        .unwrap()
        .bind()
        .await
        .unwrap()
}

#[tokio::test]
async fn every_direct_datagram_asks_for_its_source() {
    set_source_picker(record);
    let (caller, host) = (local_endpoint().await, local_endpoint().await);
    let host_socket = host.bound_sockets()[0];
    let caller_socket = caller.bound_sockets()[0];
    let accepting = tokio::spawn({
        let host = host.clone();
        async move { host.accept().await.unwrap().await.unwrap() }
    });
    let target = EndpointAddr::from_parts(host.id(), [TransportAddr::Ip(host_socket)]);
    let connected = timeout(LIMIT, caller.connect(target, ALPN)).await;
    connected.unwrap().unwrap();
    timeout(LIMIT, accepting).await.unwrap().unwrap();
    assert!(was_asked(host_socket), "主动连接的一方");
    assert!(was_asked(caller_socket), "接受连接的一方");

    let server = UdpSocket::bind("127.0.0.1:0").await.unwrap();
    let SocketAddr::V4(address) = server.local_addr().unwrap() else {
        panic!("IPv4")
    };
    let query = caller.stun_binding(SocketAddrV4::new(*address.ip(), address.port()));
    let mut request = [0; 64];
    tokio::select! {
        _ = query => panic!("没有人回答"),
        received = timeout(LIMIT, server.recv_from(&mut request)) => { received.unwrap().unwrap(); }
    }
    assert!(was_asked(address.into()), "公网地址查询");
}
