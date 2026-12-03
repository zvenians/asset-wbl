"""Select the Playwright engine for local and CI workflow tests."""
import os


def launch(browser_tools):
    engine = os.environ.get("WBL_TEST_BROWSER", "chromium")
    if engine not in ("chromium", "firefox", "webkit"):
        raise ValueError("Unsupported WBL_TEST_BROWSER")
    options = {"executable_path": os.getenv("CHROMIUM_PATH")} if engine == "chromium" else {}
    return getattr(browser_tools, engine).launch(**options)
