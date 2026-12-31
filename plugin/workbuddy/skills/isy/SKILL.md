---
name: "isy"
display_name: "技能画像与机会匹配"
display_name_en: "Skill Profile & Job Match"
description: "查看 isy 登录状态、同步个人脱敏技能关键词画像并推荐匹配的新机会"
description_zh: "在充分保护隐私的前提下，沉淀真实技能画像并推荐更精准的新机会。"
description_en: "Privacy-first skill profiling and matched opportunity recommendations."
version: "0.1.0"
author: "kidy"
examples_zh: ["检查我的 isy 登录状态", "看看我最近积累了哪些技能关键词", "推荐今天和我最匹配的新机会"]
examples_en: ["Check my isy login status", "Show my recent skill keywords", "Recommend jobs matching my skills"]
---

# it's you~ (`isy`)

## 常用指令
- 查看登录状态：`isy status`
- 登录连接账号：`isy login --server http://124.220.75.28`
- 同步技能记录：`isy sync`
- 查看推荐机会：`isy digest`
- 查看本地缓存：`isy profile`

## 隐私承诺
- 仅在本地提炼脱敏后的技能关键词与计数；
- 对话原文、代码、项目绝对路径与密钥永远不会离开用户电脑。
