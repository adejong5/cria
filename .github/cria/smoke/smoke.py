#!/usr/bin/env python3
"""Release smoke test for a running Cria instance, through its API.

    smoke.py http://127.0.0.1:3456            the API checks
    smoke.py http://127.0.0.1:3456 --push     also a push to a real browser

It registers throwaway users, so the instance needs registration enabled
(service.enableregistration) and should be a test instance. It needs only
Python's standard library; --push also needs Firefox, geckodriver and the
selenium package, and the instance needs its push keys set.

Not covered: Google. Linking needs a person in a browser.
See "Releases" in docs/cria/contributing.md.
"""
import argparse
import base64
import datetime
import functools
import http.server
import json
import os
import shutil
import sys
import threading
import time
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
failed = []


def check(what, ok, detail=''):
    print(('ok    ' if ok else 'FAIL  ') + what + (': ' + str(detail) if detail and not ok else ''))
    if not ok:
        failed.append(what)
    return ok


class API:
    def __init__(self, base):
        self.base = base.rstrip('/') + '/api'
        self.token = None

    def call(self, method, path, body=None, version='v2'):
        request = urllib.request.Request(
            f'{self.base}/{version}{path}', method=method,
            data=json.dumps(body).encode() if body is not None else None)
        if body is not None:
            request.add_header('Content-Type', 'application/json')
        if self.token:
            request.add_header('Authorization', 'Bearer ' + self.token)
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                text = response.read()
                return response.status, (json.loads(text) if text else None)
        except urllib.error.HTTPError as error:
            text = error.read()
            try:
                return error.code, json.loads(text)
            except ValueError:
                return error.code, text[:200]

    def new_user(self, prefix):
        """Registers a user with a random name and password, and logs in."""
        name = prefix + base64.b16encode(os.urandom(4)).decode().lower()
        password = base64.b64encode(os.urandom(18)).decode()
        status, _ = self.call('POST', '/register', {
            'username': name, 'email': name + '@example.com', 'password': password}, 'v1')
        if status == 429:
            sys.exit('Could not register a user: the instance limits how often (status 429). Wait a minute.')
        if status != 200:
            sys.exit(f'Could not register a user (status {status}). Is registration enabled?')
        _, login = self.call('POST', '/login', {'username': name, 'password': password}, 'v1')
        self.token = login['token']
        return name


def api_checks(api):

    status, info = api.call('GET', '/cria/info')
    check('the server says which Cria it is', status == 200 and info.get('version'), info)
    print('      Cria', info.get('version'), 'on Vikunja', info.get('vikunja_version'))

    status, project = api.call('POST', '/projects', {'title': 'Smoke test store'})
    if not check('a project is created', status == 201, project):
        return
    project_id = project['id']

    # A recurring task moves to its next date when it is completed: the
    # first Thursday after its due date that is not in the past.
    due = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=1)).replace(
        hour=9, minute=0, second=0, microsecond=0)
    status, task = api.call('POST', f'/projects/{project_id}/tasks',
                            {'title': 'Bins', 'due_date': due.strftime('%Y-%m-%dT%H:%M:%SZ')})
    check('a task is created', status == 201, task)
    task_id = task['id']
    status, schedule = api.call('PUT', f'/tasks/{task_id}/schedule', {
        'rrule': 'FREQ=WEEKLY;BYDAY=TH', 'repeat_from': 'due', 'has_time': True, 'timezone': 'UTC'})
    check('a weekly schedule is saved', status == 200 and schedule.get('rrule') == 'FREQ=WEEKLY;BYDAY=TH', schedule)
    _, task = api.call('GET', f'/tasks/{task_id}')
    task['done'] = True
    status, after = api.call('PUT', f'/tasks/{task_id}', task)
    moved = datetime.datetime.fromisoformat(after['due_date'].replace('Z', '+00:00')) if status == 200 else due
    check('completing it moves it to the next Thursday, not done',
          status == 200 and after.get('done') is False
          and due < moved <= due + datetime.timedelta(days=7)
          and moved.astimezone(datetime.timezone.utc).weekday() == 3, after)
    status, schedules = api.call('GET', f'/tasks/schedules?task_ids={task_id}')
    check('schedules are read for several tasks at once', status == 200, schedules)
    status, snoozed = api.call('POST', f'/tasks/{task_id}/snooze', {'minutes': 30})
    check('a task is snoozed', status == 201 and snoozed.get('reminder'), snoozed)

    # A store: departments in walking order, and the memory of items.
    ids = []
    for title in ('Produce', 'Dairy', 'Bakery'):
        status, department = api.call('POST', f'/projects/{project_id}/departments', {'title': title})
        ids.append(department.get('id') if status == 201 else None)
    check('departments are created', all(ids), ids)
    status, _ = api.call('PUT', f'/projects/{project_id}/departments/order', {'department_ids': [ids[1], ids[0]]})
    _, departments = api.call('GET', f'/projects/{project_id}/departments')
    check('departments are put in order',
          status == 200 and [d['title'] for d in departments] == ['Dairy', 'Produce', 'Bakery'], departments)
    _, eggs = api.call('POST', f'/projects/{project_id}/tasks', {'title': 'Eggs'})
    _, before = api.call('GET', f'/projects/{project_id}/departments/suggest?title=eggs')
    check('an item not seen before has no suggestion', before.get('item') == 'egg' and 'department' not in before, before)
    status, _ = api.call('PUT', f'/tasks/{eggs["id"]}/department', {'department_id': ids[1]})
    check('a task is put in a department', status == 200)
    _, suggestion = api.call('GET', f'/projects/{project_id}/departments/suggest?title=egg')
    check('the next "egg" is suggested the same department',
          (suggestion.get('department') or {}).get('title') == 'Dairy', suggestion)
    status, of_tasks = api.call('GET', f'/projects/{project_id}/departments/tasks')
    check("a list's departments are read at once", status == 200 and of_tasks.get('total') == 1, of_tasks)

    # Push: what the server reports. --push sends one to a browser.
    status, key = api.call('GET', '/push/key')
    check('the push key is read', status == 200, key)
    if not key.get('enabled'):
        print('      push is not set up on this instance (no VAPID keys)')
    status, settings = api.call('GET', '/push/settings')
    check('every push type can be turned off, the overdue one too',
          status == 200 and 'task.undone.overdue' in settings.get('types', {}), settings)

    # Google: only that the routes answer.
    status, google = api.call('GET', '/google')
    check('the Google link is reported', status == 200 and google.get('linked') is False, google)
    if not google.get('configured'):
        status, _ = api.call('GET', '/calendar/events?from=2026-01-05T00:00:00Z&to=2026-01-12T00:00:00Z')
        check('without an OAuth client, events answer 503', status == 503, status)
    status, event = api.call('GET', f'/tasks/{task_id}/calendar-event')
    check("a task's calendar event is reported", status == 200 and event.get('state'), event)


def push_check(base, reader, name):
    try:
        from selenium import webdriver
        from selenium.webdriver.firefox.options import Options
        from selenium.webdriver.firefox.service import Service
    except ImportError:
        sys.exit('--push needs the selenium package, Firefox and geckodriver.')

    boss = API(base)
    _, key = reader.call('GET', '/push/key')
    if not check('push is set up on the instance', key.get('enabled'), key):
        return

    # The page and its service worker, on localhost: a secure origin.
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=HERE)
    handler.log_message = lambda *args: None
    server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()

    options = Options()
    options.add_argument('-headless')
    options.set_preference('permissions.default.desktop-notification', 1)
    options.set_preference('dom.push.enabled', True)
    # A driven Firefox has its connection to the push service turned off.
    options.set_preference('dom.push.connection.enabled', True)
    # The geckodriver on the PATH, which knows its own Firefox (a snap's,
    # for one); without one, selenium finds or fetches a driver itself.
    driver = shutil.which('geckodriver')
    browser = webdriver.Firefox(options=options, service=Service(driver) if driver else None)
    try:
        browser.set_script_timeout(60)
        browser.get(f'http://127.0.0.1:{server.server_address[1]}/index.html')
        subscription = browser.execute_async_script('''
            const key = arguments[0], done = arguments[1];
            (async () => {
                window.got = [];
                navigator.serviceWorker.addEventListener('message', event => window.got.push(event.data.push));
                const registration = await navigator.serviceWorker.register('/sw.js');
                await navigator.serviceWorker.ready;
                const padded = (key + '='.repeat((4 - key.length % 4) % 4)).replace(/-/g, '+').replace(/_/g, '/');
                const bytes = Uint8Array.from(atob(padded), c => c.charCodeAt(0));
                try {
                    const s = await registration.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: bytes});
                    done(s.toJSON());
                } catch (error) {
                    done({error: String(error)});
                }
            })();''', key['public_key'])
        if not check('the browser subscribes with the server\'s key', 'error' not in subscription, subscription):
            return
        status, saved = reader.call('POST', '/push/subscriptions', {
            'endpoint': subscription['endpoint'], 'keys': subscription['keys'], 'label': 'smoke test'})
        check('the subscription is saved', status == 201, saved)

        def received(count):
            for _ in range(60):
                got = browser.execute_script('return window.got')
                if len(got) >= count:
                    return [json.loads(text) for text in got]
                time.sleep(1)
            return [json.loads(text) for text in browser.execute_script('return window.got')]

        status, result = reader.call('POST', '/push/test')
        check('the test push is sent', status == 200 and result.get('sent') == 1, result)
        got = received(1)
        check('the browser receives it', any(m.get('type') == 'cria.test' for m in got), got)

        # A real notification: another user assigns a task.
        boss.new_user('boss')
        _, me = reader.call('GET', '/user', version='v1')
        _, project = boss.call('POST', '/projects', {'title': 'Shared'})
        boss.call('PUT', f'/projects/{project["id"]}/users', {'username': name, 'permission': 1}, 'v1')
        _, task = boss.call('POST', f'/projects/{project["id"]}/tasks', {'title': 'Water the plants'})
        status, _ = boss.call('PUT', f'/tasks/{task["id"]}/assignees', {'user_id': me['id']}, 'v1')
        check('a task is assigned by another user', status == 201, status)
        assigned = []
        for _ in range(60):
            assigned = [m for m in received(0) if m.get('type') == 'task.assigned']
            if assigned:
                break
            time.sleep(1)
        check('the assignment arrives as a push, titled with the task',
              bool(assigned) and 'Water the plants' in assigned[0].get('title', ''), assigned)
    finally:
        browser.quit()
        server.shutdown()


def main():
    parser = argparse.ArgumentParser(description='Release smoke test for a running Cria instance.')
    parser.add_argument('url', help="the instance's address, like http://127.0.0.1:3456")
    parser.add_argument('--push', action='store_true', help='also send a push to a headless Firefox')
    args = parser.parse_args()
    # Few users: an instance limits how often they are registered.
    api = API(args.url)
    name = api.new_user('smoke')
    api_checks(api)
    if args.push:
        push_check(args.url, api, name)
    if failed:
        sys.exit(f'{len(failed)} check(s) failed')
    print('All checks passed.')


if __name__ == '__main__':
    main()
