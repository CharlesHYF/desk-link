/*!
 * 发送 IP 数据报前，由调用方决定从本机哪个地址发出
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    net::{IpAddr, SocketAddr},
    sync::OnceLock,
};

/// 参数是目标地址和原本要用的来源地址，返回实际使用的来源地址，`None` 表示由系统决定。
pub type SourcePicker = fn(SocketAddr, Option<IpAddr>) -> Option<IpAddr>;

static PICKER: OnceLock<SourcePicker> = OnceLock::new();

/// 设置整个进程使用的函数，只有第一次有效。
pub fn set_source_picker(picker: SourcePicker) {
    PICKER.get_or_init(|| picker);
}

pub(super) fn pick(destination: SocketAddr, source: Option<IpAddr>) -> Option<IpAddr> {
    PICKER
        .get()
        .map_or(source, |picker| picker(destination, source))
}
