/*!
 * 打开第三方代码的许可清单，清单由 tools/build_licenses.py 生成并编译进程序
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{path::Path, process::Command};

use anyhow::{Context, Result};

use crate::store::write_atomic;

const TEXT: &str = include_str!("../../assets/licenses.txt");
const FILE_NAME: &str = "licenses.txt";

/// 把清单写到数据目录，用系统自带的文本编辑器打开。
pub fn open(data_dir: &Path) -> Result<()> {
    let path = data_dir.join(FILE_NAME);
    // 记事本靠开头的 BOM 认出 UTF-8。
    write_atomic(&path, format!("\u{FEFF}{TEXT}").as_bytes())?;
    let mut command = if cfg!(windows) { Command::new("notepad.exe") } else { Command::new("/usr/bin/open") };
    if !cfg!(windows) {
        command.arg("-t");
    }
    let mut child = command.arg(&path).spawn().context("open the text editor")?;
    std::thread::spawn(move || {
        let _ = child.wait();
    });
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_list_names_the_borrowed_code() {
        for name in ["remote-control", "SudoVDA", "uulan", "egui v", "tailscale.com v"] {
            assert!(TEXT.contains(name), "{name}");
        }
    }
}
