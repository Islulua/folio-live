"""Render two offline reports from one chronological experiment file."""
import argparse
import json
import math
import re
from html import escape
from pathlib import Path
from statistics import median
from string import Template

ROOT = Path(__file__).resolve().parents[1]
CHECK = {'pass': '通过', 'fail': '失败', 'pending': '待验证'}
MODES = {'compare': 'kernel-compare', 'log': 'optimization-log'}


def e(value):
    return escape(str(value or '待补充'))


def number(value, total=False):
    if value is None:
        return None
    samples = value if isinstance(value, list) else [value]
    if not samples or any(type(v) not in (int, float) or not math.isfinite(v)
                          or v < 0 or (total and v == 0) for v in samples):
        raise ValueError('Invalid microsecond measurement')
    return median(samples)


def table(headings, rows):
    head = ''.join('<th scope="col">'+s+'</th>' for s in headings)
    content = ''.join('<tr>'+''.join('<td>'+s+'</td>' for s in row)+'</tr>' for row in rows)
    return '<div tabindex="0" class="scroll"><table><thead><tr>'+head+'</tr></thead><tbody>'+content+'</tbody></table></div>'


def speed(ref, run):
    if not ref or any(r['check'] != 'pass' or not r['time'] for r in (ref, run)):
        return '—'
    return f"{ref['time']/run['time']:.3f}×"


def duration(t):
    return '未测' if t is None else f'{t:.6g}'


def render(data, mode):
    if data.get('schema') != 1 or not data.get('runs'):
        raise ValueError('Expected schema 1 and at least a baseline')
    runs = {}
    for raw in data['runs']:
        key, parent = raw['id'], raw.get('parent')
        if not re.fullmatch(r'[A-Za-z0-9_.-]+', key) or key in runs:
            raise ValueError('Invalid or repeated version ID')
        if (runs and parent not in runs) or (not runs and parent is not None):
            raise ValueError('Invalid parent for '+key)
        check = raw.get('check', 'pending')
        if check not in CHECK:
            raise ValueError('Invalid correctness status')
        runs[key] = dict(raw, check=check, time=number(raw.get('total_us'), True),
                         parts={k: number(v) for k, v in raw.get('modules_us', {}).items()})
    base = next(iter(runs.values()))
    maximum = max((r['time'] or 0 for r in runs.values())) or 1
    log = mode == 'log'
    rows, entries, evidence = [], [], []
    for key, r in runs.items():
        parent = runs.get(r.get('parent'))
        t = r['time']
        bar = '' if t is None else f'<i style="width:{100*t/maximum:.3f}%"></i>'
        row = [f'<a href="#run-{key}">{key}</a>' if log else key, CHECK[r['check']], duration(t)+bar]
        if log:
            row += [e(parent['id']) if parent else '—', speed(parent, r)]
        rows.append(row + ['基线' if r is base else speed(base, r)])
        evidence.append([key, e(r.get('change')), e(r.get('source')), e(r.get('analysis'))])
        fields = [('假设','hypothesis'),('改动','change'),('证据','source'),('分析','analysis'),('决策','decision'),('下一步','next')]
        if r is base:
            fields = fields[1:]
        notes = ''.join(f'<dt>{label}</dt><dd>{e(r.get(k))}</dd>' for label, k in fields)
        parts = ' · '.join(e(k)+' '+duration(v)+(' μs' if v is not None else '') for k,v in r['parts'].items())
        entries.append(f'<article id="run-{key}"><h3>{key}　{e(r.get("change"))}</h3><p>{parts or "模块待测"}</p><dl>{notes}</dl></article>')
    overall = table(['版本','正确性','总延迟 (μs)']+(['父版本','单步'] if log else [])+['累计加速比'], rows)
    modules = []
    for name in dict.fromkeys(k for r in runs.values() for k in r['parts']):
        ref = base['parts'].get(name)
        row = [e(name)]
        for r in runs.values():
            value = r['parts'].get(name)
            delta = ''
            if r is not base and ref is not None and value is not None:
                delta = f' ({value-ref:+.6g})'
            row.append(duration(value)+delta)
        modules.append(row)
    template = Template((ROOT/'profiles'/MODES[mode]/'template.html').read_text(encoding='utf8'))
    summary = e(data.get('summary'))
    body = template.substitute(overall=overall, baseline=base['id'], summary=summary,
                               entries=''.join(entries),
                               modules=table(['模块 (μs)',*runs],modules) if modules else '<p>模块待测</p>',
                               evidence=table(['版本','改动','来源','分析'],evidence))
    css = (ROOT/'assets/example.html').read_text(encoding='utf8').split('<style>')[1].split('</style>')[0]
    css += """
    main{max-width:920px}table{font-size:15px}td,th{vertical-align:top}
    #overall+.scroll :is(td,th),#history+.scroll :is(td,th),#modules+.scroll :is(td,th){white-space:nowrap;text-align:right;font-variant-numeric:tabular-nums}
    table tr>:first-child{text-align:left!important}td:nth-child(3):has(i){min-width:145px}
    i{display:block;height:6px;background:var(--accent);margin-top:6px}
    article{border-left:3px solid var(--accent);padding-left:20px;margin:40px 0}
    dl{display:grid;grid-template-columns:5em 1fr;gap:10px}dt{color:var(--muted)}dd{margin:0}
    small,dd,td{overflow-wrap:anywhere}h3{break-after:avoid}"""
    kind = '优化过程记录' if log else 'Kernel 性能对比'
    flag = '示例数据 · 非实测　/　' if data.get('example') is not False else ''
    name = e(data['title'])
    points = [dict(ID=r["id"], Parent=r.get("parent"), Time=r["time"],
                   Check=r["check"], Change=r.get("change"), Decision=r.get("decision"))
              for r in runs.values()]
    fields = dict(project=data.get("project"), topic=data.get("topic") or data["title"],
                  agent=data.get("agent"), status=data.get("status"), type=MODES[mode],
                  tags=",".join(data.get("tags", [])), runs=json.dumps(points, ensure_ascii=False))
    metadata = "".join(f'<meta name="folio:{k}" content="{e(v)}">' for k,v in fields.items() if v)
    return f"""<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
{metadata}<title>{flag}{name} · {kind}</title><meta name="description" content="{flag}{summary}">
<style>{css}</style></head><body><main><header><small>{flag}{kind}</small>
<h1>{name}</h1><p>{e(data.get('goal')) if log else summary}</p></header>
<h2 id="context">测试口径</h2><p>{e(data.get('context'))}</p><p>{e(data.get('method'))}</p>
{body}<footer>未测与零耗时分开记录。缺少可比数据或正确性未通过时，加速比显示为“—”。</footer></main></body></html>"""


if __name__ == '__main__':
    cli = argparse.ArgumentParser()
    cli.add_argument('source',type=Path)
    cli.add_argument('mode',choices=MODES)
    cli.add_argument('output',type=Path)
    args = cli.parse_args()
    if args.output.suffix.lower() != '.html' or args.output.resolve() == args.source.resolve():
        cli.error('Choose a separate HTML output path')
    args.output.write_text(render(json.loads(args.source.read_text(encoding='utf8')),args.mode),encoding='utf8')
