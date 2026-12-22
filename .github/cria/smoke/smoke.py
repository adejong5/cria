#!/usr/bin/env python3
"""Release smoke test for a running Cria instance, through its API.

    smoke.py http://127.0.0.1:3456            the API checks
    smoke.py http://127.0.0.1:3456 --push     also a push to a real browser

It registers throwaway users, so the instance needs registration enabled
(service.enableregistration) and should be a test instance. It needs only
Python's standard library; --push also needs Firefox, geckodriver and the
selenium package, and the instance needs its push keys set.

The AI part asks the instance's language model, when it has one, and checks
only that it is refused properly when it has none. That the model answers
is checked; what it answered is shown, with LOOK where it isn't as expected. Not covered: speech, which
needs a clip of someone speaking, and Google, where linking needs a person in
a browser.
See "Releases" in docs/cria/contributing.md.
"""
import argparse
import base64
import datetime
import json
import os
import shutil
import sys
import time
import urllib.error
import urllib.request

failed = []


class Stop(Exception):
    """A step failed that the rest of its part needs."""


class Unusable(Exception):
    """The instance can't be reached, or gives no user to test with."""


def check(what, ok, detail=''):
    print(('ok    ' if ok else 'FAIL  ') + what + (': ' + str(detail) if detail and not ok else ''))
    if not ok:
        failed.append(what)
    return bool(ok)


def look(what, ok, detail=''):
    """What a language model answered: for a person to read, and no failure.
    A smaller model can answer otherwise on a server that works."""
    print(('ok    ' if ok else 'LOOK  ') + what + (': ' + str(detail) if detail and not ok else ''))


def need(what, ok, detail=''):
    """A check the following steps build on: they are skipped when it fails."""
    if not check(what, ok, detail):
        raise Stop(what)


def part(name, run, *args):
    """Runs one part of the test. A failed need ends the part, not the run."""
    try:
        run(*args)
    except Stop:
        print(f'      the rest of "{name}" is skipped')
    except Unusable as error:
        check(f'"{name}" runs to its end', False, error)
    except Exception as error:  # an answer of a shape no check expected
        check(f'"{name}" runs to its end', False, repr(error))


def has(answer, *keys):
    """Whether the answer is an object with all of these keys set."""
    return isinstance(answer, dict) and all(answer.get(key) for key in keys)


class API:
    def __init__(self, base):
        self.base = base.rstrip('/') + '/api'
        self.token = None

    def call(self, method, path, body=None, version='v2', timeout=30):
        request = urllib.request.Request(
            f'{self.base}/{version}{path}', method=method,
            data=json.dumps(body).encode() if body is not None else None)
        if body is not None:
            request.add_header('Content-Type', 'application/json')
        if self.token:
            request.add_header('Authorization', 'Bearer ' + self.token)
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                text = response.read()
                return response.status, (json.loads(text) if text else None)
        except urllib.error.HTTPError as error:
            text = error.read()
            try:
                return error.code, json.loads(text)
            except ValueError:
                # Always an object or a list, so that callers can look into it.
                return error.code, {'not_json': text[:200].decode(errors='replace')}
        except (urllib.error.URLError, OSError) as error:
            raise Unusable(f'Could not reach {self.base}: {error}') from error

    def new_user(self, prefix):
        """Registers a user with a random name and password, and logs in."""
        name = prefix + base64.b16encode(os.urandom(4)).decode().lower()
        password = base64.b64encode(os.urandom(18)).decode()
        status, _ = self.call('POST', '/register', {
            'username': name, 'email': name + '@example.com', 'password': password}, 'v1')
        if status == 429:
            raise Unusable('Could not register a user: the instance limits how often (status 429). Wait a minute.')
        if status != 200:
            raise Unusable(f'Could not register a user (status {status}). Is registration enabled?')
        status, login = self.call('POST', '/login', {'username': name, 'password': password}, 'v1')
        if not has(login, 'token'):
            raise Unusable(f'Could not log in as the new user (status {status}).')
        self.token = login['token']
        return name


def about(api):
    status, info = api.call('GET', '/cria/info')
    if check('the server says which Cria it is', status == 200 and has(info, 'version'), info):
        print('      Cria', info.get('version'), 'on Vikunja', info.get('vikunja_version'))


def recurring(api, project_id):
    # A recurring task moves to its next date when it is completed: the
    # first Thursday after its due date that is not in the past.
    due = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=1)).replace(
        hour=9, minute=0, second=0, microsecond=0)
    status, task = api.call('POST', f'/projects/{project_id}/tasks',
                            {'title': 'Bins', 'due_date': due.strftime('%Y-%m-%dT%H:%M:%SZ')})
    need('a task is created', status == 201 and has(task, 'id'), task)
    task_id = task['id']
    status, schedule = api.call('PUT', f'/tasks/{task_id}/schedule', {
        'rrule': 'FREQ=WEEKLY;BYDAY=TH', 'repeat_from': 'due', 'has_time': True, 'timezone': 'UTC'})
    need('a weekly schedule is saved', status == 200 and schedule.get('rrule') == 'FREQ=WEEKLY;BYDAY=TH', schedule)
    status, task = api.call('GET', f'/tasks/{task_id}')
    need('the task is read', status == 200 and has(task, 'id'), task)
    task['done'] = True
    status, after = api.call('PUT', f'/tasks/{task_id}', task)
    moved = due
    if status == 200 and has(after, 'due_date'):
        moved = datetime.datetime.fromisoformat(after['due_date'].replace('Z', '+00:00'))
    check('completing it moves it to the next Thursday, not done',
          status == 200 and after.get('done') is False
          and due < moved <= due + datetime.timedelta(days=7)
          and moved.astimezone(datetime.timezone.utc).weekday() == 3, after)
    status, schedules = api.call('GET', f'/tasks/schedules?task_ids={task_id}')
    check("the bulk read of schedules has the task's rule",
          status == 200 and 'FREQ=WEEKLY;BYDAY=TH' in json.dumps(schedules), schedules)
    status, snoozed = api.call('POST', f'/tasks/{task_id}/snooze', {'minutes': 30})
    check('a task is snoozed', status == 201 and has(snoozed, 'reminder'), snoozed)
    status, event = api.call('GET', f'/tasks/{task_id}/calendar-event')
    check("a task's calendar event is reported", status == 200 and has(event, 'state'), event)


def store(api, project_id):
    # A store: departments in walking order, and the memory of items.
    ids = []
    for title in ('Produce', 'Dairy', 'Bakery'):
        status, department = api.call('POST', f'/projects/{project_id}/departments', {'title': title})
        need(f'the department {title} is created', status == 201 and has(department, 'id'), department)
        ids.append(department['id'])
    status, _ = api.call('PUT', f'/projects/{project_id}/departments/order', {'department_ids': [ids[1], ids[0]]})
    _, departments = api.call('GET', f'/projects/{project_id}/departments')
    check('departments are put in order',
          status == 200 and isinstance(departments, list)
          and [d.get('title') for d in departments] == ['Dairy', 'Produce', 'Bakery'], departments)
    status, eggs = api.call('POST', f'/projects/{project_id}/tasks', {'title': 'Eggs'})
    need('an item is added', status == 201 and has(eggs, 'id'), eggs)
    status, before = api.call('GET', f'/projects/{project_id}/departments/suggest?title=eggs')
    # A server with a language model has it guess, for a list that has departments.
    guessed = before.get('source') == 'model' and has(before.get('department'), 'id')
    check("an item not seen before has no suggestion, or the model's guess",
          status == 200 and before.get('item') == 'egg' and ('department' not in before or guessed), before)
    status, _ = api.call('PUT', f'/tasks/{eggs["id"]}/department', {'department_id': ids[1]})
    check('a task is put in a department', status == 200, status)
    status, suggestion = api.call('GET', f'/projects/{project_id}/departments/suggest?title=egg')
    check('the next "egg" is suggested the same department',
          status == 200 and (suggestion.get('department') or {}).get('title') == 'Dairy'
          and suggestion.get('source') == 'remembered', suggestion)
    status, of_tasks = api.call('GET', f'/projects/{project_id}/departments/tasks')
    check("a list's departments are read at once", status == 200 and of_tasks.get('total') == 1, of_tasks)


def reported(api):
    # Push: what the server reports. --push sends one to a browser.
    status, key = api.call('GET', '/push/key')
    if check('the push key is read', status == 200 and isinstance(key, dict), key) and not key.get('enabled'):
        print('      push is not set up on this instance (no VAPID keys)')
    status, settings = api.call('GET', '/push/settings')
    check('every push type can be turned off, the overdue one too',
          status == 200 and 'task.undone.overdue' in (settings.get('types') or {}), settings)

    # Google: only that the routes answer.
    status, google = api.call('GET', '/google')
    if check('the Google link is reported', status == 200 and google.get('linked') is False, google) \
            and not google.get('configured'):
        status, _ = api.call('GET', '/calendar/events?from=2026-01-05T00:00:00Z&to=2026-01-12T00:00:00Z')
        check('without an OAuth client, events answer 503', status == 503, status)


def ai(api, project_id):
    status, state = api.call('GET', '/ai')
    need('the server says whether it has AI', status == 200 and isinstance(state, dict) and 'enabled' in state, state)
    sentence = {'text': 'water the plants tomorrow at 9am', 'list_id': project_id, 'timezone': 'UTC'}
    if not state['enabled']:
        print('      AI is not set up on this instance (no model server)')
        status, refused = api.call('POST', '/ai/parse-task', sentence)
        check('without a model, a sentence answers 503', status == 503 and refused.get('code') == 90060, refused)
        return
    print('      AI answers with', state.get('model'), '(speech set up)' if state.get('speech') else '(no speech)')
    need('the model server answers and has the model', state.get('ready'), state)

    # A model takes its seconds, the first time more: it has to be loaded.
    # That it answers is checked; what the model made of it is only shown.
    status, read = api.call('POST', '/ai/parse-task', sentence, timeout=180)
    if check('a sentence is read as a task', status == 200 and has(read, 'title'), read):
        look('with a day, and its time', read.get('due_date') and read.get('due_time') == '09:00', read)
        look('and no day or time left in its title', 'tomorrow' not in read['title'].lower() and '9' not in read['title'], read)

    status, task = api.call('POST', f'/projects/{project_id}/tasks', {'title': 'Descale the kettle'})
    need('a task to ask about is created', status == 201 and has(task, 'id'), task)
    status, answer = api.call('POST', '/ai/ask', {'question': 'What is in Smoke test store?', 'timezone': 'UTC'}, timeout=180)
    if check('a question is answered', status == 200 and has(answer, 'answer'), answer):
        look('from the tasks themselves', task['id'] in [each.get('id') for each in answer.get('tasks') or []], answer)

    status, times = api.call('POST', '/ai/schedule', {'task_id': task['id'], 'timezone': 'UTC'}, timeout=180)
    if check('times are looked for', status == 200 and isinstance(times.get('slots'), list), times):
        look('and some are found', len(times['slots']) > 0, times)


def api_checks(api):
    part('about', about, api)
    status, project = api.call('POST', '/projects', {'title': 'Smoke test store'})
    if check('a project is created', status == 201 and has(project, 'id'), project):
        part('a recurring task', recurring, api, project['id'])
        part('a store', store, api, project['id'])
        part('AI', ai, api, project['id'])
    part('what the server reports', reported, api)


def push_check(base, reader, name):
    from selenium import webdriver
    from selenium.webdriver.firefox.options import Options
    from selenium.webdriver.firefox.service import Service

    boss = API(base)
    _, key = reader.call('GET', '/push/key')
    need('push is set up on the instance', has(key, 'enabled', 'public_key'), key)

    options = Options()
    options.add_argument('-headless')
    options.set_preference('permissions.default.desktop-notification', 1)
    options.set_preference('dom.push.enabled', True)
    # A driven Firefox has its connection to the push service turned off.
    options.set_preference('dom.push.connection.enabled', True)
    # Without a window there is no desktop to show notifications on:
    # Firefox shows them itself.
    options.set_preference('alerts.useSystemBackend', False)
    # The geckodriver on the PATH, which knows its own Firefox (a snap's,
    # for one); without one, selenium finds or fetches a driver itself.
    driver = shutil.which('geckodriver')
    browser = webdriver.Firefox(options=options, service=Service(driver) if driver else None)
    subscription_id = None
    try:
        browser.set_script_timeout(60)
        # A page of the app itself, and the app's own service worker. Nobody
        # is signed in there: the subscription is saved through the API below.
        browser.get(base.rstrip('/') + '/login')
        need('the app is served where browsers allow push (https, or localhost)',
             browser.execute_script('return window.isSecureContext && "serviceWorker" in navigator'))
        subscription = browser.execute_async_script('''
            const key = arguments[0], done = arguments[1];
            (async () => {
                // What the worker tells the app's pages about each push.
                window.got = [];
                navigator.serviceWorker.addEventListener('message', event => {
                    if (event.data && event.data.type === 'cria.push') {
                        window.got.push(event.data.message);
                    }
                });
                navigator.serviceWorker.startMessages();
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
        need("the browser subscribes with the server's key", has(subscription, 'endpoint', 'keys'), subscription)
        status, saved = reader.call('POST', '/push/subscriptions', {
            'endpoint': subscription['endpoint'], 'keys': subscription['keys'], 'label': 'smoke test'})
        if has(saved, 'id'):
            subscription_id = saved['id']
        need('the subscription is saved', status == 201, saved)

        def received(wanted):
            """Waits up to a minute for a push that wanted is true for, as
            the worker passed it on, and returns it, or None."""
            for _ in range(60):
                for message in browser.execute_script('return window.got'):
                    if isinstance(message, dict) and wanted(message):
                        return message
                time.sleep(1)
            return None

        def shown(title):
            """Waits up to half a minute for the worker to show a notification
            with this title: it tells the pages before the notification is up.
            Returns whether it came, and the titles that are showing."""
            titles = []
            for _ in range(30):
                titles = browser.execute_async_script('''
                    const done = arguments[0];
                    navigator.serviceWorker.ready
                        .then(registration => registration.getNotifications())
                        .then(notes => done(notes.map(note => note.title)), error => done([String(error)]));''')
                if title in titles:
                    return True, titles
                time.sleep(1)
            return False, titles

        status, result = reader.call('POST', '/push/test')
        check('the test push is sent', status == 200 and result.get('sent') == 1, result)
        check("the app's service worker receives it", received(lambda m: m.get('type') == 'cria.test') is not None)
        check('and shows it as a notification', *shown('Cria'))

        # A real notification: another user assigns a task.
        boss.new_user('boss')
        status, me = reader.call('GET', '/user', version='v1')
        need('the user reads who they are', status == 200 and has(me, 'id'), me)
        status, project = boss.call('POST', '/projects', {'title': 'Shared'})
        need('another user creates a project', status == 201 and has(project, 'id'), project)
        status, shared = boss.call('PUT', f'/projects/{project["id"]}/users', {'username': name, 'permission': 1}, 'v1')
        need('and shares it', status == 201, shared)
        status, task = boss.call('POST', f'/projects/{project["id"]}/tasks', {'title': 'Water the plants'})
        need('and creates a task', status == 201 and has(task, 'id'), task)
        status, _ = boss.call('PUT', f'/tasks/{task["id"]}/assignees', {'user_id': me['id']}, 'v1')
        need('and assigns it', status == 201, status)
        assigned = received(lambda m: m.get('type') == 'task.assigned')
        check('the assignment arrives as a push, titled with the task',
              assigned is not None and 'Water the plants' in assigned.get('title', ''), assigned)
    finally:
        # Nothing is left subscribed at the push service for the instance.
        if subscription_id is not None:
            try:
                status, _ = reader.call('DELETE', f'/push/subscriptions/{subscription_id}')
                check('the subscription is removed again', status in (200, 204), status)
            except Unusable as error:
                check('the subscription is removed again', False, error)
        browser.quit()


def main():
    parser = argparse.ArgumentParser(description='Release smoke test for a running Cria instance.')
    parser.add_argument('url', help="the instance's address, like http://127.0.0.1:3456")
    parser.add_argument('--push', action='store_true', help='also send a push to a headless Firefox')
    args = parser.parse_args()
    if args.push:
        # Before anything is done to the instance.
        try:
            import selenium  # noqa: F401
        except ImportError:
            sys.exit('--push needs the selenium package, Firefox and geckodriver.')
    # Few users: an instance limits how often they are registered.
    api = API(args.url)
    try:
        name = api.new_user('smoke')
    except Unusable as error:
        sys.exit(str(error))
    api_checks(api)
    if args.push:
        part('a push to a browser', push_check, args.url, api, name)
    if failed:
        sys.exit(f'{len(failed)} check(s) failed')
    print('All checks passed.')


if __name__ == '__main__':
    main()
