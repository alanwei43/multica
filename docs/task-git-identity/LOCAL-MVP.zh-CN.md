# v0.16.0：本机任务创建人 Git 身份

本次实现适用于**可信单账号 Linux Runtime**：Server 和 daemon 使用同一个受信任 Unix 服务账号，在同一台主机共享专用密钥目录。它不是多租户沙箱。不要在允许运行不可信 shell、与其他使用者共享 Unix 账号的 Runtime 上启用。跨机器密钥管理和共享 Runtime 的独立推送 broker 未实现。

## 启用

1. 从本分支构建并更新 Server、Web 和 Linux daemon/CLI。保留旧构建以便回滚。将 Runtime 限定为专用 owner 使用。
2. 为 Server 和 daemon 同时设置服务环境。使用真实的 **Multica 用户 UUID**；目录须仅服务账号可访问，known_hosts 事先用管理员或托管商核验过的主机密钥建立。

   ```dotenv
   MULTICA_TASK_SSH_LOCAL=1
   MULTICA_TASK_SSH_OWNER_ID=00000000-0000-4000-8000-000000000001
   MULTICA_SSH_KEY=/var/lib/multica-task-ssh
   MULTICA_TASK_SSH_KNOWN_HOSTS=/etc/multica/task-ssh-known-hosts
   # 可选：附加允许的 Git SSH 域名（逗号分隔，默认端口 22，SSH 用户 git）
   # MULTICA_TASK_SSH_ALLOWED_HOSTS=git.example.com
   ```

   未设置 `MULTICA_SSH_KEY` 时用服务账号的 `$HOME`。落盘位置为 `$MULTICA_SSH_KEY/<小写邮箱前缀>/id_rsa` 和 `id_rsa.pub`；目录绑定稳定用户 UUID，前缀冲突时拒绝复用。签入的 `user.name` 保留登录邮箱前缀的原大小写，`user.email` 用完整邮箱。现有 checkout 工作不改写历史。
3. owner 登录后打开「设置 → 个人资料 → 任务 SSH Key」，生成并复制公钥，再到目标托管平台登记。若未生成，首次经授权使用 SSH push 会尝试生成；公钥未登记时认证失败，提交仍保留，可登记后重试。不会自动覆盖、轮换或登记，页面不会返回私钥或其路径。支持 GitHub、GitLab，或显式加入的默认端口 Git SSH 域名。
4. 明确启用工作区「设置 → 代码 → 任务创建人 SSH」。**完整邮箱会写入新提交**，公开仓库尤其应先确认邮箱和公开范围。在测试仓由配置的 owner 本人创建并直接触发 Issue。Agent 先运行 `multica repo checkout <已登记仓库>`，再正常提交和 `git push origin HEAD`。恢复同一任务时重新运行 checkout 登记推送目标。已有 linked worktree 保留，需用新 checkout 路径，不应使用 `--fresh` 丢弃改动。
5. 用 `git log -1 --format='%an <%ae> | %cn <%ce>'` 和 `git config --show-origin --get user.email` 核对本地作者和提交者。用托管平台审计确认成功推送的主体、目标仓库和分支。另一人触发该 Issue 不授予创建人的 Key；无有效人类 Issue 创建者、旧版 daemon、共享本地工作区或非 Linux Runtime 不应继续使用该模式。

## 实现边界与回滚

- Git 署名与 push 权限独立。运行环境在独立 checkout 写入 `git config --local`，并在任务进程设置 `GIT_SSH_COMMAND`。SSH helper 仅对当前授权任务已登记的仓库和 checkout 请求私钥路径，不允许退回到其他 SSH key 或 host agent。仓库分支和强推策略仍由托管端保护，不在此 helper 保证范围内。
- 个人页接口要求浏览器本人会话并匹配服务器配置 owner，不返回私钥或路径。守护进程的内部 loopback API 只给当前 owner 的有效任务返回本机路径，不给外部客户端或机器身份返回私钥。密钥并未上传或自动分发到其他 Runtime。
- 关闭工作区模式、停用本机配置并重启后，可回到原 host/bot 模式，已有 creator-mode checkout 请保留并改用新路径。停用服务不会替你撤销 Git 托管端的公钥，应在托管平台撤销；不删除未推送提交。
