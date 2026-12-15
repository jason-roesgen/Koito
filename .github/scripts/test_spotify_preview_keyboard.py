"""Test Cancel focus in a running Koito synthetic demo using Chromium and ChromeDriver."""

import argparse
import json
import re
import subprocess
import time
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import build_opener, ProxyHandler, Request


def test_preview(url, driver_url, review=False, execution=False):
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
        if review:
            click("//select[option[normalize-space()='Fictional second account']]/option[normalize-space()='Fictional second account']")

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
        if review:
            wait("return !!document.querySelector('#spotify-plan-title')")
            command(base + "/window/rect", {"width": 420, "height": 860})
            wait("return window.innerWidth <= 440")
            assert execute("""
                const section = document.querySelector('#spotify-plan-title').parentElement;
                return section.scrollWidth <= section.clientWidth + 2;
            """)
            assert execute("""
                const groups = Array.from(document.querySelectorAll('ul[aria-label="Recording review groups"] > li'))
                    .filter(group => group.innerText.includes('Offline Signals'));
                groups.forEach(group => group.querySelector('details').open = true);
                const evidence = groups.map(group => group.innerText).join(' ');
                return evidence.includes('Exported time') && evidence.includes('Offline time')
                    && evidence.includes('Different UTC date') && evidence.includes('Malformed offline timestamp');
            """)
            print("PASS offline timestamp samples show calendar differences and warnings at mobile width")
            # Resolve one group at a time and wait for the response before
            # issuing another decision against the next plan revision.
            groups = execute("return document.querySelectorAll('ul[aria-label=\"Recording review groups\"] > li').length")
            assert groups > 0
            execute("""
                const group = Array.from(document.querySelectorAll('ul[aria-label="Recording review groups"] > li'))
                    .find(group => group.innerText.includes("Ambiguous catalog"));
                group.dataset.overlapReviewFixture = "true";
                group.querySelector('select').closest('details').open = true;
                const select = group.querySelector('select');
                select.value = "keep";
                select.dispatchEvent(new Event("change", {bubbles:true}));
            """)
            wait("return !!document.querySelector('[data-overlap-review-fixture] input')")
            execute("""
                const group = document.querySelector('[data-overlap-review-fixture]');
                const input = group.querySelector('input');
                Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, '8');
                input.dispatchEvent(new Event('input', {bubbles:true}));
            """)
            wait("return !document.querySelector('[data-overlap-review-fixture] button').disabled")
            execute("document.querySelector('[data-overlap-review-fixture] button').click()")
            wait("return document.body.innerText.includes('Review reopened after checking the selected track')")

            for index in range(groups):
                selector = 'ul[aria-label="Recording review groups"] > li'
                item = f"document.querySelectorAll({json.dumps(selector)})[{index}]"
                execute(f"""
                    const item = {item};
                    item.querySelector('select').closest('details').open = true;
                    const select = item.querySelector('select');
                    select.value = 'exclude';
                    select.dispatchEvent(new Event('change', {{bubbles: true}}));
                """)
                execute(f"{item}.querySelector('button').click()")
                wait(f"return {item}?.innerText.includes('· Exclude')")
            click("//button[normalize-space()='Review confirmation']")
            wait("return document.body.innerText.includes('Confirmation expires at')")
            click("//button[normalize-space()='Confirm and save plan']")
            wait("return document.body.innerText.includes('This approved plan is stale')")
            click("//button[normalize-space()='Abandon approved plan']")
            click("//button[normalize-space()='Confirm abandonment']")
            wait("return !document.querySelector('#spotify-plan-title')")
            print("PASS mobile conflict review, two-step confirmation, and stale-plan abandonment")

        if execution:
            wait("return !!document.querySelector('#spotify-plan-title')")
            groups = execute("return document.querySelectorAll('ul[aria-label=\x22Recording review groups\x22] > li').length")
            for index in range(groups):
                selector = 'ul[aria-label="Recording review groups"] > li'
                item = f"document.querySelectorAll({json.dumps(selector)})[{index}]"
                if execute(f"return {item}.innerText.includes('Keep as independent plays')"):
                    continue
                execute(f"""
                    const item = {item};
                    const select = item.querySelector('select');
                    select.closest('details').open = true;
                    select.value = 'exclude';
                    select.dispatchEvent(new Event('change', {{bubbles: true}}));
                    item.querySelector('button').click();
                """)
                wait(f"return {item}?.innerText.includes('· Exclude')")
            click("//button[normalize-space()='Review confirmation']")
            wait("return document.body.innerText.includes('Confirmation expires at')")
            click("//button[normalize-space()='Confirm and save plan']")
            wait("return document.body.innerText.includes('Approved and ready')")
            click("//select[option[normalize-space()='Interrupt and resume']]/option[normalize-space()='Interrupt and resume']")
            click("//button[normalize-space()='Start import']")
            wait("return document.body.innerText.includes('Import paused')")
            assert execute("return document.querySelector('[aria-label=\x22Import execution\x22]').innerText.includes('Committed\u005cn1')")
            click("//button[normalize-space()='Resume import']")
            wait("return document.body.innerText.includes('Import complete')")
            assert execute("return document.querySelector('[aria-label=\x22Import execution\x22]').innerText.includes('Pending\u005cn0')")
            print("PASS approved demo execution, interrupted progress, resume and final reconciliation")

    finally:
        command(base, method="DELETE")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("demo", nargs="?", default="http://127.0.0.1:5197/")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--review", action="store_true", help="also confirm a fictional plan at mobile width")
    mode.add_argument("--execution", action="store_true", help="also start, interrupt and resume a fictional import")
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
                test_preview(args.demo, "http://127.0.0.1:" + match[1], args.review, args.execution)
                break
        else:
            raise RuntimeError("ChromeDriver did not start")
    finally:
        driver.terminate()
        driver.wait(timeout=10)
        driver.stdout.close()
