---
name: isy
description: it's you~ (isy) 技能画像与职位匹配助手。当用户想查看自己的技能关键词、同步能力画像、查看推荐职位或配置偏好时使用。
---

# it's you~ (`isy`)

## 常用指令
- 查看登录状态与待同步计数：`$HOME/.local/bin/isy status`
- 登录 / 注册设备：`$HOME/.local/bin/isy login`
- 查看匹配的新职位：`$HOME/.local/bin/isy digest`
- 立即同步本地缓存到后台：`$HOME/.local/bin/isy sync`
- 查看本地未同步技能缓存：`$HOME/.local/bin/isy profile`

## 隐私原则
- 仅在本地提取归一化技能关键词与 `origin`（`user_prompt` / `tool_action` / `assistant_output`）计数；
- 绝不上传 Prompt 原文、模型回复原文、源代码、绝对路径或密钥。
