# neko-git-extract ✨

把暴露的 .git 目录一键抱回家，并在本地还原出项目小屋。支持完整镜像 .git、解析 HEAD/历史提交、批量 dump 不同 commit 的文件快照。

## 功能速览
- 完整镜像远程 `/.git/` 到本地输出目录的 `.git/`
- 自动解析 `HEAD` 与 `refs`（含 `packed-refs` 回退）
- 递归提取 Git 对象（commit/tree/blob/tag），按真实路径还原工作区
- 目录索引页面（Apache/Nginx）递归抓取
- 详细日志 `-v`（Debug/Info/Error）
- 一键梭哈 `-d/--dump`：为每个 commit 输出独立快照（以哈希命名）

## 安装
```bash
# Go 1.21+
go build -o neko-git-extract
```

## 使用方法
- 基本用法：
```bash
./neko-git-extract https://example.com/.git/
```
会在当前目录生成：`example_com_YYYYMMDDHHMM/`

- 输出目录结构：
```
example_com_202509090124/
├─ .git/
├─ <还原出的项目文件>
```

- 详细日志（排错推荐）：
```bash
./neko-git-extract -v https://example.com/.git/
```

- Dump 所有提交快照：
```bash
./neko-git-extract -d https://example.com/.git/
```
输出目录结构：
```
example_com_202509090124/
├─ .git/
├─ a9477ad297f0.../    # 提交 A 的完整文件
└─ 35000a3fccb3.../    # 提交 B 的完整文件
```

## 命令行
```text
neko-git-extract [flags] <URL>

Flags:
  -v, --verbose   开启详细日志（Debug 级别）
  -d, --dump      解析所有 commit，按哈希分别导出快照
```

## 工作原理
- 目录镜像：解析目录索引 `href` 并递归抓取，跳过 `../`、`/`、`./`、外链，使用 visited 去重
- HEAD 解析：读取 `.git/HEAD`，优先解析 `refs/...`，缺失则回退 `packed-refs`
- 对象解析：从 commit 开始递归到 tree/blob，并按路径写出文件，保留可执行位（100755）
- Dump 模式：DFS 收集从 HEAD 可达的所有提交，为每个提交创建以哈希命名的目录并还原

## 注意事项
- Pack 解包：已下载 `.pack/.idx` 并预留了解包入口；若目标仅有 pack，需实现 `git.ExtractPacksToLoose` 才能完全还原
- 仅适用于公开暴露 `.git` 的站点；若关闭目录索引或有限制，可能无法镜像完整内容
- 请在授权范围内使用本工具

## 项目结构
```
/ pkg
  / extractor   # 下载器、流程控制、解析/还原桥接
  / git         # 轻量对象/树/提交解析
  / utils       # 日志、域名与工具函数
```

## 路线图
- [ ] 解包 `.pack/.idx` 为松散对象
- [ ] 导出提交元信息（作者/时间/消息）到 `commit.json`
- [ ] `--limit N` 仅导出最近 N 个提交
- [ ] 断点续抓、下载速率限制、并发控制

## 二次元寄语
愿每一次还原，都能帮你找回不小心丢失的故事。如果喜欢，请给我一颗小星星吧 ⭐

