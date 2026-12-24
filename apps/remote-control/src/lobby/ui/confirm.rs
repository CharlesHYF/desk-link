/*!
 * 设备菜单里的锁屏、重启、关机，以及删除、重启、关机前的确认
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use rc_proto::proto::{PLATFORM_MACOS, PLATFORM_WINDOWS};

use super::*;

impl App {
    pub(super) fn power_tiles(&mut self, ui: &mut egui::Ui, device: &Dev, is_online: bool) {
        if !matches!(device.platform, PLATFORM_WINDOWS | PLATFORM_MACOS) {
            return;
        }

        let can_restart = device.platform == PLATFORM_WINDOWS;
        let hint = (!can_restart).then(|| tr("macOS 设备只支持锁屏", "Only locking works on macOS devices"));
        let tiles = [
            (ic::LOCK, tr("锁屏", "Lock"), is_online, None),
            (ic::RESTART, tr("重启", "Restart"), is_online && can_restart, hint),
            (ic::POWER, tr("关机", "Shut Down"), is_online && can_restart, hint),
        ];
        let Some(choice) = menu_tiles(ui, "power", tiles) else { return };
        ui.close();
        let action = [PowerAction::Lock, PowerAction::Restart, PowerAction::Shutdown][choice];
        if action == PowerAction::Lock {
            self.start_power(ui.ctx(), device.id, device.name.clone(), action);
        } else {
            self.confirm = Some(Confirm { id: device.id, name: device.name.clone(), what: ConfirmWhat::Power(action) });
        }
    }

    /// 由对方执行，结果用提示显示，等待期间界面照常可用。
    fn start_power(&mut self, context: &egui::Context, id: EndpointId, name: String, action: PowerAction) {
        if super::backend::PREVIEW {
            self.b.preview_only();
            return;
        }

        let backend = self.b.clone();
        let events = self.admin_events.clone();
        let thread_context = context.clone();
        let worker = std::thread::Builder::new().name("device-power".into()).spawn(move || {
            let result = backend.request(&format!("admin-power\t{id}\t{}", action.word()));
            let (tone, text) = match result {
                Ok(_) => (Tone::Ok, done_text(action, &name)),
                Err(error) => (Tone::Err, failed_text(action, &name, &format!("{error:#}"))),
            };
            Self::push_admin_event(&events, &thread_context, RemoteAdminEvent::Toast { tone, text });
        });
        if let Err(error) = worker {
            self.toast(Tone::Err, error.to_string());
        }
    }

    pub(super) fn confirm_dialog(&mut self, context: &egui::Context) {
        let Some(confirm) = self.confirm.clone() else { return };
        let words = ConfirmWords::new(&confirm);
        let (mut is_cancelled, mut is_confirmed) = (false, false);
        chrome_dialog(context, "confirm", 400.0, |ui| {
            ui.with_layout(Layout::left_to_right(Align::Min), |ui| {
                ui.spacing_mut().item_spacing.x = 14.0;
                let (badge, _) = ui.allocate_exact_size(Vec2::splat(44.0), Sense::hover());
                ui.painter().rect_filled(badge, FIELD_RADIUS, pal().red_tint);
                glyph(ui.painter(), badge.center(), words.icon, 19.0, pal().danger);
                ui.vertical(|ui| {
                    ui.spacing_mut().item_spacing.y = 4.0;
                    ui.add(egui::Label::new(RichText::new(&words.title).font(bold(17.0)).color(pal().text)).wrap());
                    ui.add(egui::Label::new(RichText::new(words.detail).size(13.0).color(pal().text2)).wrap());
                });
            });
            ui.add_space(20.0);
            dialog_buttons(ui, |ui| {
                is_confirmed =
                    Btn::new(words.button).look(Look::Danger).height(36.0).min_width(88.0).show(ui).clicked();
                is_cancelled = Btn::new(tr("取消", "Cancel")).height(36.0).min_width(88.0).show(ui).clicked();
            });
        });
        if is_confirmed {
            self.confirm = None;
            match confirm.what {
                ConfirmWhat::Remove { there } => self.delete(confirm, there),
                ConfirmWhat::Power(action) => self.start_power(context, confirm.id, confirm.name, action),
            }
        } else if is_cancelled {
            self.confirm = None;
        }
    }
}

struct ConfirmWords {
    icon: char,
    title: String,
    detail: &'static str,
    button: &'static str,
}

impl ConfirmWords {
    fn new(confirm: &Confirm) -> ConfirmWords {
        let name = &confirm.name;
        let (icon, title, detail, button) = match confirm.what {
            ConfirmWhat::Remove { .. } => (
                ic::DEL,
                if is_en() { format!("Remove \"{name}\"?") } else { format!("删除「{name}」？") },
                tr(
                    "两台电脑会互相移除对方。以后要控制它，需要重新输入验证码。",
                    "Each computer forgets the other. To control it later, enter a verification code again.",
                ),
                tr("删除", "Remove"),
            ),
            ConfirmWhat::Power(PowerAction::Shutdown) => (
                ic::POWER,
                if is_en() { format!("Shut down \"{name}\"?") } else { format!("关闭「{name}」？") },
                tr(
                    "对方没有保存的内容会丢失。关机后要有人按下电源键才能再连上。",
                    "Unsaved work on that computer is lost. Someone has to press its power button before you can connect again.",
                ),
                tr("关机", "Shut Down"),
            ),
            ConfirmWhat::Power(_) => (
                ic::RESTART,
                if is_en() { format!("Restart \"{name}\"?") } else { format!("重启「{name}」？") },
                tr("对方没有保存的内容会丢失。", "Unsaved work on that computer is lost."),
                tr("重启", "Restart"),
            ),
        };
        ConfirmWords { icon, title, detail, button }
    }
}

fn done_text(action: PowerAction, name: &str) -> String {
    match (action, is_en()) {
        (PowerAction::Lock, false) => format!("「{name}」已锁屏"),
        (PowerAction::Restart, false) => format!("「{name}」正在重启"),
        (PowerAction::Shutdown, false) => format!("「{name}」正在关机"),
        (PowerAction::Lock, true) => format!("\"{name}\" is locked"),
        (PowerAction::Restart, true) => format!("\"{name}\" is restarting"),
        (PowerAction::Shutdown, true) => format!("\"{name}\" is shutting down"),
    }
}

fn failed_text(action: PowerAction, name: &str, reason: &str) -> String {
    let what = match action {
        PowerAction::Lock => tr("锁屏", "Locking"),
        PowerAction::Restart => tr("重启", "Restarting"),
        PowerAction::Shutdown => tr("关机", "Shutting down"),
    };
    if is_en() { format!("{what} \"{name}\" failed: {reason}") } else { format!("「{name}」{what}失败：{reason}") }
}
