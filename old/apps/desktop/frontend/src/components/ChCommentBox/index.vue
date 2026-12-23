<!--
评论回复组件，支持发表、回复、点赞、展开收起回复、排序与删除自己的评论
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-comment-box ch-cbox"
	>
		<div
			class="ch-cbox__top"
		>
			<b>
				{{ "评论 " }}

				<span>
					{{ totalCount }}
				</span>
			</b>

			<div
				class="ch-cbox__sort"
			>
				<button
					type="button"
					:class="{
						'is-on': sortMode === 'hot',
					}"
					@click="sortMode = 'hot'"
				>
					最热
				</button>

				<button
					type="button"
					:class="{
						'is-on': sortMode === 'new',
					}"
					@click="sortMode = 'new'"
				>
					最新
				</button>
			</div>
		</div>

		<div
			class="ch-cbox__editor"
		>
			<ChAvatar
				:name="user"
				:size="ROOT_AVATAR_SIZE"
			/>

			<div
				class="ch-cbox__field"
			>
				<textarea
					v-model="draftText"
					rows="1"
					placeholder="写下你的评论…"
					@input="fitTextarea"
					@keydown="submitByShortcut($event, null)"
				>
				</textarea>

				<div
					class="ch-cbox__bar"
				>
					<span>
						{{ SHORTCUT_HINT }}
					</span>

					<button
						type="button"
						class="ch-btn ch-btn--primary ch-btn--sm"
						:disabled="!draftText.trim()"
						@click="submitComment(null)"
					>
						<span
							class="ch-btn__label"
						>
							发表评论
						</span>
					</button>
				</div>
			</div>
		</div>

		<ul
			class="ch-cbox__list"
		>
			<li
				v-for="comment in sortedComments"
				:key="comment.id"
				class="ch-cbox__item"
				:class="{
					'is-new': comment.isNew,
					'is-out': removingId === comment.id,
				}"
			>
				<ChAvatar
					:name="comment.user"
					:size="ROOT_AVATAR_SIZE"
				/>

				<div
					class="ch-cbox__main"
				>
					<div
						class="ch-cbox__head"
					>
						<b>
							{{ comment.user }}
						</b>

						<small>
							{{ comment.time || "刚刚" }}
						</small>
					</div>

					<div
						class="ch-cbox__text"
					>
						{{ comment.text }}
					</div>

					<div
						class="ch-cbox__acts"
					>
						<button
							type="button"
							:class="{
								'is-on': comment.isLiked,
								'is-pop': poppingId === comment.id,
							}"
							:aria-pressed="Boolean(comment.isLiked)"
							@click="toggleLike(comment)"
						>
							<span
								class="ch-cbox__icon"
								v-html="ICONS.heart"
							>
							</span>

							<span>
								{{ comment.likes || 0 }}
							</span>
						</button>

						<button
							type="button"
							@click="openReply(comment)"
						>
							回复
						</button>

						<button
							v-if="comment.user === user"
							type="button"
							@click="deleteComment(comment)"
						>
							删除
						</button>
					</div>

					<div
						v-if="replyTargetId === comment.id"
						class="ch-cbox__slot"
					>
						<div
							class="ch-cbox__editor"
						>
							<ChAvatar
								:name="user"
								:size="REPLY_AVATAR_SIZE"
							/>

							<div
								class="ch-cbox__field"
							>
								<textarea
									ref="replyInputRef"
									v-model="replyText"
									rows="1"
									:placeholder="`回复 @${replyToName}`"
									@input="fitTextarea"
									@keydown="submitByShortcut($event, comment)"
								>
								</textarea>

								<div
									class="ch-cbox__bar"
								>
									<span>
										{{ SHORTCUT_HINT }}
									</span>

									<button
										type="button"
										class="ch-btn ch-btn--ghost ch-btn--sm"
										@click="closeReply"
									>
										<span
											class="ch-btn__label"
										>
											取消
										</span>
									</button>

									<button
										type="button"
										class="ch-btn ch-btn--primary ch-btn--sm"
										:disabled="!replyText.trim()"
										@click="submitComment(comment)"
									>
										<span
											class="ch-btn__label"
										>
											回复
										</span>
									</button>
								</div>
							</div>
						</div>
					</div>

					<div
						v-if="comment.replies && comment.replies.length"
						class="ch-cbox__replies"
						:class="{
							'is-open': comment.isOpen !== false,
						}"
					>
						<button
							type="button"
							class="ch-cbox__more"
							:aria-expanded="comment.isOpen !== false"
							@click="toggleReplies(comment)"
						>
							<span
								class="ch-cbox__caret"
								v-html="ICONS.chev"
							>
							</span>

							<span>
								{{ comment.isOpen === false ? "展开" : "收起" }} {{ comment.replies.length }} 条回复
							</span>
						</button>

						<div
							class="ch-cbox__rwrap"
						>
							<ul>
								<li
									v-for="reply in comment.replies"
									:key="reply.id"
									class="ch-cbox__item"
									:class="{
										'is-new': reply.isNew,
										'is-out': removingId === reply.id,
									}"
								>
									<ChAvatar
										:name="reply.user"
										:size="REPLY_AVATAR_SIZE"
									/>

									<div
										class="ch-cbox__main"
									>
										<div
											class="ch-cbox__head"
										>
											<b>
												{{ reply.user }}
											</b>

											<span
												v-if="reply.to"
												class="ch-cbox__to"
											>
												回复 @{{ reply.to }}
											</span>

											<small>
												{{ reply.time || "刚刚" }}
											</small>
										</div>

										<div
											class="ch-cbox__text"
										>
											{{ reply.text }}
										</div>

										<div
											class="ch-cbox__acts"
										>
											<button
												type="button"
												:class="{
													'is-on': reply.isLiked,
													'is-pop': poppingId === reply.id,
												}"
												:aria-pressed="Boolean(reply.isLiked)"
												@click="toggleLike(reply)"
											>
												<span
													class="ch-cbox__icon"
													v-html="ICONS.heart"
												>
												</span>

												<span>
													{{ reply.likes || 0 }}
												</span>
											</button>

											<button
												type="button"
												@click="openReply(reply, comment)"
											>
												回复
											</button>

											<button
												v-if="reply.user === user"
												type="button"
												@click="deleteComment(reply, comment)"
											>
												删除
											</button>
										</div>
									</div>
								</li>
							</ul>
						</div>
					</div>
				</div>
			</li>
		</ul>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import ChAvatar from "@/components/ChAvatar/index.vue";
import { ICONS } from "@/utils/icons";

import type { CommentItem, CommentSubmitPayload } from "@/types";

interface CommentBoxProps {
	user?: string;
	data?: CommentItem[];
}

const ROOT_AVATAR_SIZE = 36;

const REPLY_AVATAR_SIZE = 28;

const REMOVE_DELAY_MS = 260;

const NEW_ID_BASE = 1000;

const SHORTCUT_HINT = "⌘ / Ctrl + Enter 发送";

const props = withDefaults(defineProps<CommentBoxProps>(), {
	user: "我",
	data: () => [],
});

const emit = defineEmits<{
	comment: [payload: CommentSubmitPayload];
	like: [comment: CommentItem];
	remove: [comment: CommentItem];
}>();

const comments = ref<CommentItem[]>(cloneComments(props.data));
const sortMode = ref<"hot" | "new">("hot");
const draftText = ref("");
const replyText = ref("");
const replyTargetId = ref<number | null>(null);
const replyRootId = ref<number | null>(null);
const replyToName = ref("");
const replyInputRef = ref<HTMLTextAreaElement[] | HTMLTextAreaElement | null>(null);
const poppingId = ref<number | null>(null);
const removingId = ref<number | null>(null);
let sequence = NEW_ID_BASE;

const sortedComments = computed<CommentItem[]>(() => {
	const list = comments.value.slice();

	if (sortMode.value === "hot") {
		return list.sort((first, second) => (second.likes || 0) - (first.likes || 0));
	}

	return list.sort((first, second) => second.id - first.id);
});

const totalCount = computed(() => {
	let count = 0;

	for (const comment of comments.value) {
		count += 1 + (comment.replies ? comment.replies.length : 0);
	}

	return count;
});

watch(() => props.data, (nextData) => {
	comments.value = cloneComments(nextData);
});

/**
 * 深拷贝评论数据，组件内部修改不影响外部
 * @param source 原始评论
 */
function cloneComments(source: CommentItem[]): CommentItem[] {
	const cloned: CommentItem[] = [];

	for (const comment of source) {
		const replies: CommentItem[] = [];

		for (const reply of comment.replies || []) {
			replies.push({
				...reply,
			});
		}

		cloned.push({
			...comment,
			replies,
		});
	}

	return cloned;
}

/**
 * 根据内容自动调整文本域高度
 * @param event 输入事件
 */
function fitTextarea(event: Event): void {
	const textarea = event.target as HTMLTextAreaElement;
	textarea.style.height = "auto";
	textarea.style.height = `${textarea.scrollHeight}px`;
}

/**
 * 点赞或取消点赞并播放弹跳动画
 * @param comment 评论
 */
function toggleLike(comment: CommentItem): void {
	comment.isLiked = !comment.isLiked;
	comment.likes = (comment.likes || 0) + (comment.isLiked ? 1 : -1);
	poppingId.value = null;
	requestAnimationFrame(() => {
		poppingId.value = comment.id;
	});
	emit("like", comment);
}

/**
 * 在目标评论下方打开回复编辑器
 * @param target 被回复的评论
 * @param root 回复所属的根评论
 */
function openReply(target: CommentItem, root?: CommentItem): void {
	const rootComment = root ?? target;
	replyTargetId.value = rootComment.id;
	replyRootId.value = target.id;
	replyToName.value = target.user;
	replyText.value = "";
	void nextTick(() => {
		const element = replyInputRef.value;
		const textarea = Array.isArray(element) ? element[0] : element;

		if (textarea) {
			textarea.focus();
		}
	});
}

/**
 * 关闭回复编辑器
 */
function closeReply(): void {
	replyTargetId.value = null;
	replyRootId.value = null;
	replyText.value = "";
}

/**
 * 查找评论及其所属根评论
 * @param commentId 评论编号
 */
function findComment(commentId: number): CommentItem | null {
	for (const comment of comments.value) {
		if (comment.id === commentId) {
			return comment;
		}

		for (const reply of comment.replies || []) {
			if (reply.id === commentId) {
				return reply;
			}
		}
	}

	return null;
}

/**
 * Ctrl 或 Cmd 加回车提交
 * @param event 键盘事件
 * @param root 回复所属的根评论，发表新评论时为空
 */
function submitByShortcut(event: KeyboardEvent, root: CommentItem | null): void {
	if (event.key !== "Enter" || !(event.metaKey || event.ctrlKey)) {
		return;
	}

	event.preventDefault();
	submitComment(root);
}

/**
 * 展开或收起回复列表
 * @param comment 根评论
 */
function toggleReplies(comment: CommentItem): void {
	comment.isOpen = comment.isOpen === false;
}

/**
 * 删除自己的评论，先播放退出动画
 * @param comment 待删除的评论
 * @param root 回复所属的根评论
 */
function deleteComment(comment: CommentItem, root?: CommentItem): void {
	removingId.value = comment.id;
	setTimeout(() => {
		removingId.value = null;

		if (root) {
			const remaining: CommentItem[] = [];

			for (const reply of root.replies || []) {
				if (reply.id !== comment.id) {
					remaining.push(reply);
				}
			}

			root.replies = remaining;
		} else {
			const remaining: CommentItem[] = [];

			for (const item of comments.value) {
				if (item.id !== comment.id) {
					remaining.push(item);
				}
			}

			comments.value = remaining;
		}

		emit("remove", comment);
	}, REMOVE_DELAY_MS);
}

/**
 * 发表评论或回复，回复统一挂在根评论下并记录被回复人
 * @param root 回复所属的根评论，发表新评论时为空
 */
function submitComment(root: CommentItem | null): void {
	const text = (root ? replyText.value : draftText.value).trim();

	if (!text) {
		return;
	}

	sequence++;
	const comment: CommentItem = {
		id: sequence,
		user: props.user,
		text,
		likes: 0,
		time: "刚刚",
		isNew: true,
	};

	if (root) {
		const target = replyRootId.value === null ? root : findComment(replyRootId.value);
		comment.to = target ? target.user : root.user;
		root.replies = [
			...(root.replies || []),
			comment,
		];
		root.isOpen = true;
		closeReply();
	} else {
		comments.value = [
			comment,
			...comments.value,
		];
		sortMode.value = "new";
		draftText.value = "";
	}

	emit("comment", {
		comment,
		replyTo: root ? root.id : null,
	});
}
</script>
