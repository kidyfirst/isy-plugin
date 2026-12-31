-- Idempotent seed script for the 3 initial jobs from local dev.
-- Safe to re-run: INSERT OR IGNORE will never overwrite existing jobs.

INSERT OR IGNORE INTO jobs (
    job_id, source, external_id, title, company, city, remote,
    salary_min_k, salary_max_k, url, description, tags,
    status, published_at, created_at, updated_at
) VALUES
(
    'job_boss_442395dadf8069c103R80tW6EVNV',
    'boss',
    '442395dadf8069c103R80tW6EVNV',
    '[测试] 语音识别工程师',
    '追一科技',
    '深圳',
    0,
    0,
    0,
    'https://www.zhipin.com/job_detail/442395dadf8069c103R80tW6EVNV.html',
    '参考 BOSS 直聘公开职位录入（未登录状态薪资与部分要求折叠）：
1. 研究语音识别相关算法（声学模型、语言模型、解码器）；
2. 负责语音识别引擎开发；
3. 将语音识别技术集成到公司机器人产品中；
4. 跟踪国内外语音识别技术动态。
要求：1-3年经验，硕士/博士（声学/计算机/数学/统计相关专业），熟悉 C/C++、Python 与深度学习。',
    '["c++", "c", "python", "asr", "speech-recognition", "deep-learning", "acoustic-model", "language-model"]',
    'published',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
),
(
    'job_boss_5de8e3ace15900500nd_2dS8ElZS',
    'boss',
    '5de8e3ace15900500nd_2dS8ElZS',
    '[测试] c++软件工程师',
    '深圳领聚科技有限公司',
    '深圳',
    0,
    0,
    0,
    'https://www.zhipin.com/job_detail/5de8e3ace15900500nd_2dS8ElZS.html',
    '参考 BOSS 直聘公开职位录入（未登录状态薪资与部分要求折叠）：
1. 使用 C++ 和 Qt 设计位移激光干涉仪上位机软件架构并开发核心模块；
2. 主导设备驱动、工业通信接口及确定性数据采集链路开发；
3. 将工业总线协议（BISS-C、EtherCAT、EnDat、CAN）接入上位机业务层；
4. 与光学、电子、机械团队协作进行系统误差预算分析与软件优化。
要求：5-10年经验，本科（计算机/自动化/测控相关专业）。',
    '["c++", "qt", "ethercat", "can", "biss-c", "endat", "device-driver", "data-acquisition"]',
    'published',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
),
(
    'job_test_frontend_ts',
    'manual',
    'test-frontend-ts',
    '[测试] 前端工程师 (TypeScript)',
    'it''s you~ 测试科技',
    '深圳',
    1,
    25,
    40,
    'https://example.com/jobs/frontend-ts',
    '用于验证自动推送（≥90% 匹配）与手动批量推送的测试职位。',
    '["typescript"]',
    'published',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
);
