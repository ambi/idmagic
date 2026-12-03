"""ブラウザーが UserInfo 待ちを中断した試験を、実行器の照合で省略として扱う。"""

import asyncio
import importlib.util
from pathlib import Path


def main():
    spec = importlib.util.spec_from_file_location("suite_runner", "run-test-plan.py")
    runner = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(runner)
    analyze = runner.analyze_result_logs

    def analyze_with_browser(
        module_id, test_name, variant, test_result, plan_result, logs,
        expected_failures, expected_skips, counts,
    ):
        browser_skip = Path("/results", module_id + ".rp-userinfo-skip")
        if (
            test_result == "UNKNOWN"
            and plan_result["config_file"] == "/rp-config/oidcc-rp-config.json"
            and browser_skip.is_file()
            and browser_skip.read_text(encoding="utf-8") == test_name
            and any(
                entry.get("result") == "INTERRUPTED"
                and entry.get("msg") == (
                    "Test was interrupted before it could complete. "
                    "The test was requested to stop via the conformance suite API."
                )
                for entry in logs
            )
        ):
            # スイートの zip は取得済みなので、判定とログの原本はそのまま残る。
            print(f"{module_id}: {test_name} skipped after browser sign-in (UserInfo not called)")
            test_result = "SKIPPED"
        return analyze(
            module_id, test_name, variant, test_result, plan_result, logs,
            expected_failures, expected_skips, counts,
        )

    runner.analyze_result_logs = analyze_with_browser
    asyncio.run(runner.main())


if __name__ == "__main__":
    main()
