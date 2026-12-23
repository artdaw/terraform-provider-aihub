#!/usr/bin/env python3
"""Run the SMM team that Terraform defined.

Usage:
  terraform output -raw team > team.json
  python3 team.py "Announce point-in-time restore for all plans"

The lead calls ask_<member> tools. This script sends each call to that
member and returns the answer to the lead, until the lead gives a final answer.
Standard library only.
"""
import json
import os
import sys
import urllib.parse
import urllib.error
import urllib.request

MAX_ROUNDS = 12  # stops a lead that keeps calling tools


def api_key(name):
    """Return the agent's own key if it has one, else the shared key.

    OPENROUTER_AGENT_KEYS is a JSON object, {"<agent>": "<key>"}. If it is set,
    every agent needs an entry, so that no call goes around its spend limit.
    """
    keys = os.environ.get("OPENROUTER_AGENT_KEYS")
    if not keys:
        return os.environ["OPENROUTER_API_KEY"]
    key = json.loads(keys).get(name)
    if not key:
        raise SystemExit(f"OPENROUTER_AGENT_KEYS has no key for '{name}'.")
    return key


def chat(name, agent, messages):
    """Send the agent's spec plus the new messages to its endpoint."""
    body = dict(agent["spec"], messages=agent["spec"]["messages"] + messages)
    url = agent["base_url"].rstrip("/") + "/chat/completions"
    headers = {"Content-Type": "application/json"}
    # Send the key only to OpenRouter, never to another host.
    if urllib.parse.urlparse(url).hostname == "openrouter.ai":
        headers["Authorization"] = "Bearer " + api_key(name)
    req = urllib.request.Request(url, json.dumps(body).encode(), headers)
    try:
        with urllib.request.urlopen(req, timeout=600) as resp:
            choice = json.load(resp)["choices"][0]
    except urllib.error.HTTPError as err:
        raise SystemExit(f"{err.code} from {url}: {err.read().decode(errors='replace')}")
    return choice["message"], choice.get("finish_reason")


def run_tool(team, call):
    """Run one ask_<member> call. Errors go back to the lead as text."""
    name = call["function"]["name"].removeprefix("ask_")
    member = team["members"].get(name)
    if member is None:
        return f"ERROR: no team member '{name}'."
    try:
        args = json.loads(call["function"]["arguments"] or "{}")
    except json.JSONDecodeError:
        return "ERROR: the tool arguments are not valid JSON."
    if not args.get("task"):
        return "ERROR: 'task' is required."
    prompt = args["task"]
    if args.get("context"):
        prompt += "\n\n## Context\n\n" + args["context"]
    print(f"[lead -> {name}] {args['task'][:100]}", file=sys.stderr)
    msg, finish = chat(name, member, [{"role": "user", "content": prompt}])
    # Reasoning models can spend all max_tokens before they write the answer.
    return msg.get("content") or f"ERROR: {name} returned no text (finish_reason={finish})."


def run(team, request):
    history = [{"role": "user", "content": request}]
    for _ in range(MAX_ROUNDS):
        msg, _ = chat("lead", team["lead"], history)
        history.append(msg)
        calls = msg.get("tool_calls") or []
        if not calls:
            return msg["content"]
        for call in calls:
            history.append({
                "role": "tool",
                "tool_call_id": call["id"],
                "content": run_tool(team, call),
            })
    raise SystemExit(f"The lead did not finish in {MAX_ROUNDS} rounds.")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    with open("team.json") as f:
        team = json.load(f)
    print(run(team, sys.argv[1]))
