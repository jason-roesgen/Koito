"""Test Cancel focus in a running Koito synthetic demo using Chromium and ChromeDriver."""

import argparse
import json
import re
import subprocess
import time
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import build_opener, ProxyHandler, Request


def test_preview(url, driver_url):
    client = build_opener(ProxyHandler({}))

    def command(path, body=None, method=None):
        data = json.dumps(body).encode() if body is not None else None
        request = Request(driver_url + path, data, {"Content-Type": "application/json"}, method=method)
        try:
            with client.open(request, timeout=30) as response:
                return json.load(response)["value"]
        except HTTPError as error:
            result = json.load(error)["value"]
            raise AssertionError(f"{path}: {result.get('message')}") from None

    session = command("/session", {"capabilities": {"alwaysMatch": {
        "browserName": "chrome",
        "goog:chromeOptions": {"args": ["--headless", "--no-first-run", "--disable-background-networking"]},
    }}})["sessionId"]
    base = f"/session/{session}"

    def execute(script):
        return command(base + "/execute/sync", {"script": script, "args": []})

    def wait(script):
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            value = execute(script)
            if value:
                return value
            time.sleep(0.05)
        raise AssertionError(f"Browser condition timed out: {script}")

    def element(xpath):
        key = "element-6066-11e4-a52e-4f735466cecf"
        return command(base + "/element", {"using": "xpath", "value": xpath})[key]

    def click(xpath):
        command(base + f"/element/{element(xpath)}/click", {})

    try:
        command(base + "/url", {"url": url})
        wait("return document.body.innerText.includes('Synthetic demo')")
        wait("return !!document.querySelector('svg.lucide-settings-2')")
        execute("document.querySelector('svg.lucide-settings-2').closest('a').click()")
        wait("return !!document.querySelector('[role=tab]')")
        click("//button[@role='tab' and normalize-space()='Listening Sources']")
        click("//summary[normalize-space()='Preview Spotify history']")
        wait("return !!document.querySelector('#spotify-preview')")
        click("//button[normalize-space()='Analyze files']")
        cancel = element("//button[normalize-space()='Cancel analysis']")
        execute("Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Cancel analysis').focus()")
        assert execute("return document.activeElement.textContent.trim()") == "Cancel analysis"
        command(base + f"/element/{cancel}/value", {"text": "\ue007"})
        wait("return Array.from(document.querySelectorAll('[role=status]')).some(e => e.textContent.trim() === 'Preview canceled.')")
        assert execute("return document.activeElement.textContent.trim()") == "Analyze files"
        click("//button[normalize-space()='Analyze files']")
        wait("return !!document.querySelector('#spotify-preview-results')")
        print("PASS keyboard cancellation restores focus to Analyze files, and retry completes")
    finally:
        command(base, method="DELETE")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("demo", nargs="?", default="http://127.0.0.1:5197/")
    args = parser.parse_args()
    address = urlsplit(args.demo)
    if address.scheme != "http" or address.hostname != "127.0.0.1" or address.username is not None or not address.port:
        parser.error("Use a loopback-only synthetic demo URL, including its port.")
    driver = subprocess.Popen(["chromedriver", "--port=0"], stdout=subprocess.PIPE,
                              stderr=subprocess.STDOUT, text=True)
    try:
        for line in driver.stdout:
            match = re.search(r"started successfully on port (\d+)", line)
            if match:
                test_preview(args.demo, "http://127.0.0.1:" + match[1])
                break
        else:
            raise RuntimeError("ChromeDriver did not start")
    finally:
        driver.terminate()
        driver.wait(timeout=10)
        driver.stdout.close()
