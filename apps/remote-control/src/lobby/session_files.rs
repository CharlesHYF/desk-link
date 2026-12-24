/*!
 * 首页代替会话窗口发送文件：把进度和结果写回会话窗口
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    io::Write,
    process::ChildStdin,
    sync::mpsc::{Sender, channel},
};

use crate::{
    files::api::{TransferSnapshot, TransferState},
    i18n::tr,
    log,
    view::send_files::{NOTICE, PROGRESS},
};

/// 一个会话窗口发起的发送。
pub(super) struct SessionFiles {
    lines: Sender<String>,
    /// 会话窗口请求过发送，还没有结果
    is_sending: bool,
    /// 发送过程中遇到的问题，发送完成时一起显示
    problem: Option<String>,
    /// 已经提示过开始发送的任务
    announced: Vec<u128>,
    progress: String,
}

impl SessionFiles {
    /// 会话窗口卡住时写入会阻塞，所以在单独的线程里写。
    pub(super) fn new(mut input: ChildStdin) -> SessionFiles {
        let (lines, waiting) = channel::<String>();
        let writer = std::thread::Builder::new().name("session lines".into()).spawn(move || {
            for line in waiting {
                if writeln!(input, "{line}").is_err() {
                    break;
                }
            }
        });
        if let Err(e) = writer {
            log!("lobby: session lines: {e}");
        }
        SessionFiles { lines, is_sending: false, problem: None, announced: Vec::new(), progress: String::new() }
    }

    pub(super) fn begin(&mut self) {
        self.is_sending = true;
        self.problem = None;
    }

    /// 发送失败，或者有些文件被跳过。
    pub(super) fn report_problem(&mut self, message: &str) {
        if !self.is_sending {
            return;
        }
        self.problem = Some(message.to_owned());
        self.notify(tr("文件没有发出去", "Files not sent"), message);
        if self.progress.is_empty() {
            self.is_sending = false;
        }
    }

    /// 和这台电脑之间的传输有变化。
    pub(super) fn follow(&mut self, jobs: &[TransferSnapshot]) {
        let has_new_pending =
            jobs.iter().any(|job| matches!(job.state, TransferState::Pending) && !self.announced.contains(&job.id));
        if !self.is_sending {
            self.announced = jobs.iter().map(|job| job.id).collect();
            return;
        }
        let mut active: Vec<&TransferSnapshot> = Vec::new();
        let mut is_over = has_new_pending;
        for job in jobs {
            match job.state {
                TransferState::Queued | TransferState::Running | TransferState::Interrupted => active.push(job),
                TransferState::Complete => {
                    let detail = self.problem.take().unwrap_or_else(|| job.label.clone());
                    self.notify(tr("文件已发送", "Files sent"), &detail);
                    is_over = true;
                }
                TransferState::Cancelled => {
                    self.notify(tr("已取消发送", "Sending cancelled"), &job.label);
                    is_over = true;
                }
                // 失败的原因已经由 report_problem 提示过
                TransferState::Failed => is_over = true,
                TransferState::Pending => {}
            }
        }
        for job in &active {
            if !self.announced.contains(&job.id) {
                self.notify(tr("正在发送文件", "Sending files"), &job.label);
            }
        }
        if active.is_empty() && has_new_pending {
            let detail = tr("连上对方后自动开始", "Starts once the other computer is reachable");
            self.notify(tr("文件在等待发送", "Files are waiting to be sent"), detail);
        }
        self.announced = jobs.iter().map(|job| job.id).collect();
        self.is_sending = !(active.is_empty() && is_over);
        let progress = describe_progress(&active);
        if progress != self.progress {
            self.write(format!("{PROGRESS}{progress}"));
            self.progress = progress;
        }
    }

    fn notify(&self, title: &str, detail: &str) {
        let detail: String = detail.chars().map(|c| if c.is_control() { ' ' } else { c }).collect();
        self.write(format!("{NOTICE}{title}\t{detail}"));
    }

    fn write(&self, line: String) {
        // 会话窗口已经关闭时不用再告诉它
        let _ = self.lines.send(line);
    }
}

/// 所有任务合在一起的进度，没有任务时为空。
fn describe_progress(active: &[&TransferSnapshot]) -> String {
    if active.is_empty() {
        return String::new();
    }
    if active.iter().any(|job| matches!(job.state, TransferState::Interrupted)) {
        return tr("重连中", "Reconnecting").to_owned();
    }
    let done: u64 = active.iter().map(|job| job.bytes_done).sum();
    let total: u64 = active.iter().map(|job| job.bytes_total).sum();
    format!("{}%", done.saturating_mul(100).checked_div(total).unwrap_or(0).min(100))
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::mpsc::Receiver;

    fn sender() -> (SessionFiles, Receiver<String>) {
        let (lines, written) = channel();
        (
            SessionFiles { lines, is_sending: false, problem: None, announced: Vec::new(), progress: String::new() },
            written,
        )
    }

    fn job(id: u128, bytes_done: u64, state: TransferState) -> TransferSnapshot {
        TransferSnapshot { id, label: format!("{id}.txt"), bytes_done, bytes_total: 200, state }
    }

    fn lines(written: &Receiver<String>) -> Vec<String> {
        written.try_iter().collect()
    }

    #[test]
    fn a_session_hears_about_its_transfer_from_start_to_end() {
        let (mut files, written) = sender();
        files.begin();
        files.follow(&[job(1, 0, TransferState::Queued)]);
        files.follow(&[job(1, 1, TransferState::Running)]);
        files.follow(&[job(1, 100, TransferState::Running)]);
        files.follow(&[job(1, 200, TransferState::Complete)]);
        files.follow(&[]);
        let expected = vec![
            format!("{NOTICE}{}\t1.txt", tr("正在发送文件", "Sending files")),
            format!("{PROGRESS}0%"),
            format!("{PROGRESS}50%"),
            format!("{NOTICE}{}\t1.txt", tr("文件已发送", "Files sent")),
            PROGRESS.to_owned(),
        ];
        assert_eq!(lines(&written), expected);
    }

    #[test]
    fn a_session_hears_why_nothing_was_sent() {
        let (mut files, written) = sender();
        files.begin();
        files.report_problem("对方\n拒绝");
        assert_eq!(lines(&written), [format!("{NOTICE}{}\t对方 拒绝", tr("文件没有发出去", "Files not sent"))]);
        // 后面的传输不是这个窗口发起的
        files.follow(&[job(2, 0, TransferState::Running)]);
        files.report_problem("别的问题");
        assert!(lines(&written).is_empty());
    }

    #[test]
    fn skipped_files_are_named_when_the_rest_arrived() {
        let (mut files, written) = sender();
        files.begin();
        files.follow(&[job(1, 0, TransferState::Running)]);
        files.report_problem("已跳过 1 个");
        files.follow(&[job(1, 200, TransferState::Complete)]);
        assert!(lines(&written).contains(&format!("{NOTICE}{}\t已跳过 1 个", tr("文件已发送", "Files sent"))));
    }

    #[test]
    fn only_newly_queued_files_are_reported_as_waiting() {
        let (mut files, written) = sender();
        files.follow(&[job(1, 0, TransferState::Pending)]);
        files.begin();
        files.follow(&[job(1, 0, TransferState::Pending)]);
        assert!(lines(&written).is_empty());
        files.follow(&[job(1, 0, TransferState::Pending), job(2, 0, TransferState::Pending)]);
        assert_eq!(lines(&written).len(), 1);
    }
}
