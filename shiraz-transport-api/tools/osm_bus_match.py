#!/usr/bin/env python3
import json, re, math, sys, os, collections, unicodedata

SRC = sys.argv[1] if len(sys.argv) > 1 else 'src'
OUT = sys.argv[2] if len(sys.argv) > 2 else 'out'
os.makedirs(OUT, exist_ok=True)

FA = '۰۱۲۳۴۵۶۷۸۹'; AR = '٠١٢٣٤٥٦٧٨٩'
def fold(s):
    if not s: return ''
    s = unicodedata.normalize('NFC', s)
    s = s.replace('ي', 'ی').replace('ك', 'ک').replace('ى', 'ی').replace('ة', 'ه').replace('ؤ', 'و').replace('إ', 'ا').replace('أ', 'ا').replace('آ', 'ا')
    s = s.replace('‌', ' ').replace('‏', '').replace('‎', '')
    s = re.sub(r'[ً-ْٰ]', '', s)
    for i, c in enumerate(FA): s = s.replace(c, str(i))
    for i, c in enumerate(AR): s = s.replace(c, str(i))
    s = s.lower()
    return ' '.join(s.split())

FIXES = [("بولوار", "بلوار"), ("بلاور", "بلوار"), ("چهار راه", "چهارراه"), ("چهاراه", "چهارراه"), ("چهاررااه", "چهارراه"), ("چهاررراه", "چهارراه"),
         ("(ع)", ""), ("(ص)", ""), ("(عج)", ""), ("(ره)", ""), ("ایسگاه", "ایستگاه"), ("حسینه", "حسینیه"), ("ولعصر", "ولیعصر"), ("ولی عصر", "ولیعصر"),
         ("امان حسین", "امام حسین")]
def key(name):
    s = name
    for a, b in FIXES: s = s.replace(a, b)
    s = fold(s)
    s = re.sub(r'\s+ع$', '', s)
    return s.replace(' ', '')

STOPWORDS = {'ایستگاه', 'میدان', 'بلوار', 'خیابان', 'چهارراه', 'پایانه', 'شهید', 'کوچه', 'سه', 'راه', 'سهراه', 'پل', 'شهرک', 'ورودی',
             'بیمارستان', 'دانشگاه', 'پارک', 'درمانگاه', 'مسجد', 'حسینیه', 'بهداشت', 'مدرسه', 'ترمینال', 'پمپ', 'بنزین', 'گاز', 'داروخانه',
             'بانک', 'اول', 'دوم', 'سوم', 'چهارم', 'پنجم', 'آخر', 'اخر', 'منبع', 'آب', 'اب', 'محله', 'ای', 'سر', 'انتهای', 'ابتدای', 'روستای', 'روستا',
             'کوی', 'مجتمع', 'متری', 'بیست', 'هشت', 'اتوبوس', 'شهرداری', 'منطقه', 'کلینیک', 'مرکز', 'خانه', 'فرهنگسرا', 'ورزشگاه', 'زمین'}
def tokens(name):
    s = name
    for a, b in FIXES: s = s.replace(a, b)
    s = fold(re.sub(r'\([^)]*\)', ' ', s))
    return {t for t in re.split(r'[\s\-–/،,]+', s) if t}

def clean_osm_name(n):
    n = re.sub(r'\s*\([۰-۹0-9\s,،/]+\)\s*$', '', n)
    n = re.sub(r'\s*-\s*(رفت|برگشت|شمالی|جنوبی|شرقی|غربی)\s*$', '', n)
    return n.strip()

osm = json.load(open('osm_bus.json'))
nodes = {e['id']: e for e in osm['elements'] if e['type'] == 'node'}
ways = {e['id']: e for e in osm['elements'] if e['type'] == 'way'}
rels = [e for e in osm['elements'] if e['type'] == 'relation']
stops_doc = json.load(open(f'{SRC}/busStops.json'))
routes_doc = json.load(open(f'{SRC}/busRoutes.json'))
our_stops = stops_doc['stops']; our_routes = routes_doc['routes']

def lat_ref(s): return ''.join(str(FA.index(c)) if c in FA else c for c in (s or ''))

def rel_stops(r):
    seq = []
    for m in r['members']:
        if m['type'] != 'node' or m['ref'] not in nodes: continue
        n = nodes[m['ref']]; name = n.get('tags', {}).get('name')
        if not name: continue
        name = clean_osm_name(name)
        if seq and key(seq[-1]['name']) == key(name):
            if m['role'].startswith('platform'): seq[-1] = {'name': name, 'id': n['id'], 'lat': n['lat'], 'lon': n['lon']}
            continue
        seq.append({'name': name, 'id': n['id'], 'lat': n['lat'], 'lon': n['lon']})
    return seq

def chain_ways(r, gap=300):
    parts = []; cur = []
    for m in r['members']:
        if m['type'] != 'way' or m['ref'] not in ways: continue
        g = [(p['lon'], p['lat']) for p in ways[m['ref']].get('geometry', []) if p]
        if len(g) < 2: continue
        if cur:
            d0, d1 = hav(cur[-1], g[0]), hav(cur[-1], g[-1])
            if min(d0, d1) > gap:
                parts.append(cur); cur = []
            elif d1 < d0:
                g = g[::-1]
        if cur and g[0] == cur[-1]: g = g[1:]
        for pt in g:
            if cur and hav(cur[-1], pt) > 1500:
                parts.append(cur); cur = []
            cur.append(pt)
    if cur: parts.append(cur)
    return [p for p in parts if len(p) >= 2]

def shape_parts(rel):
    return [simplify(p) for p in chain_ways(rel)]

def longest(parts):
    return max(parts, key=len) if parts else []

def parts_dist(parts, p):
    return min((line_dist(x, p) for x in parts if len(x) > 1), default=float('inf'))

def parts_length_km(parts):
    return round(sum(length_km(x) for x in parts), 2)

def simplify(pts, tol=0.00004):
    if len(pts) < 3: return pts
    def perp(p, a, b):
        if a == b: return math.hypot(p[0]-a[0], p[1]-a[1])
        t = ((p[0]-a[0])*(b[0]-a[0]) + (p[1]-a[1])*(b[1]-a[1])) / ((b[0]-a[0])**2 + (b[1]-a[1])**2)
        t = max(0, min(1, t)); x, y = a[0]+t*(b[0]-a[0]), a[1]+t*(b[1]-a[1])
        return math.hypot(p[0]-x, p[1]-y)
    keep = [False]*len(pts); keep[0] = keep[-1] = True
    stack = [(0, len(pts)-1)]
    while stack:
        i, j = stack.pop()
        best, bi = 0, -1
        for k in range(i+1, j):
            dd = perp(pts[k], pts[i], pts[j])
            if dd > best: best, bi = dd, k
        if best > tol:
            keep[bi] = True; stack.append((i, bi)); stack.append((bi, j))
    return [p for p, k in zip(pts, keep) if k]

def hav(a, b):
    R = 6371000.0
    la1, lo1, la2, lo2 = map(math.radians, (a[1], a[0], b[1], b[0]))
    h = math.sin((la2-la1)/2)**2 + math.cos(la1)*math.cos(la2)*math.sin((lo2-lo1)/2)**2
    return 2*R*math.asin(math.sqrt(h))
def length_km(pts): return round(sum(hav(a, b) for a, b in zip(pts, pts[1:]))/1000, 2)

by_ref = collections.defaultdict(list)
for r in rels:
    by_ref[lat_ref(r['tags'].get('ref'))].append(r)

pool = []
node_refs = collections.defaultdict(set)
for r in rels:
    for m in r['members']:
        if m['type'] == 'node': node_refs[m['ref']].add(lat_ref(r['tags'].get('ref')))
for n in nodes.values():
    name = n.get('tags', {}).get('name')
    if not name: continue
    if n['tags'].get('highway') == 'bus_stop' or n['tags'].get('public_transport') in ('platform', 'stop_position'):
        pool.append({'id': n['id'], 'name': clean_osm_name(name), 'lat': n['lat'], 'lon': n['lon'], 'refs': node_refs.get(n['id'], set())})
pool_by_key = collections.defaultdict(list)
for p in pool: pool_by_key[key(p['name'])].append(p)

def name_match(a, b):
    ka, kb = key(a), key(b)
    if ka == kb: return 3
    ta, tb = tokens(a) - STOPWORDS, tokens(b) - STOPWORDS
    if ta and tb and (ta <= tb or tb <= ta): return 2
    if len(ka) >= 5 and len(kb) >= 5 and (ka in kb or kb in ka): return 1
    return 0

def generic(name):
    return len(key(name)) < 6 or not (tokens(name) - STOPWORDS)

def cluster(points, radius=350):
    best = None
    for c in points:
        grp = [p for p in points if hav((c['lon'], c['lat']), (p['lon'], p['lat'])) <= radius]
        if best is None or len(grp) > len(best): best = grp
    lat = sum(p['lat'] for p in best)/len(best); lon = sum(p['lon'] for p in best)/len(best)
    rep = min(best, key=lambda p: hav((lon, lat), (p['lon'], p['lat'])))
    return rep, best

stop_by_id = {s['id']: s for s in our_stops}

def plat_seq(r):
    out = []
    for m in r['members']:
        if m['type'] != 'node' or m['ref'] not in nodes or not m['role'].startswith('platform'): continue
        n = nodes[m['ref']]; name = clean_osm_name(n.get('tags', {}).get('name') or '')
        if out and (out[-1]['id'] == n['id'] or (name and key(out[-1]['name']) == key(name))): continue
        out.append({'id': n['id'], 'name': name, 'lat': n['lat'], 'lon': n['lon']})
    return out

def align(our_names, osm_seq, line=None):
    n, m = len(our_names), len(osm_seq)
    if n < 2 or m < 2: return {}
    score = [[0]*m for _ in range(n)]
    for i, nm in enumerate(our_names):
        for j, o in enumerate(osm_seq):
            if o['name']:
                score[i][j] = max(name_match(x, o['name']) for x in nm)
    if score[0][0] == 0 and any(score[0]) is False: score[0][0] = 1
    if score[n-1][m-1] == 0 and any(score[n-1]) is False: score[n-1][m-1] = 1
    NEG = -1
    best = [[NEG]*m for _ in range(n)]; prev = [[None]*m for _ in range(n)]
    for i in range(n):
        for j in range(m):
            if score[i][j] == 0: continue
            b, p = 0, None
            for i2 in range(i):
                for j2 in range(j):
                    if best[i2][j2] > b: b, p = best[i2][j2], (i2, j2)
            best[i][j] = b + score[i][j]; prev[i][j] = p
    end = max(((best[i][j], (i, j)) for i in range(n) for j in range(m)), key=lambda x: x[0])
    if end[0] <= 0: return {}
    chain = []; cur = end[1]
    while cur: chain.append(cur); cur = prev[cur[0]][cur[1]]
    chain.reverse()
    out = {i: (osm_seq[j], 'name') for i, j in chain}
    anchors = chain
    if anchors[0] != (0, 0) and 0 not in out and score[0][0] >= 0: anchors = [(0, 0)] + anchors; out[0] = (osm_seq[0], 'order')
    if anchors[-1] != (n-1, m-1) and (n-1) not in out: anchors = anchors + [(n-1, m-1)]; out[n-1] = (osm_seq[m-1], 'order')
    for (i1, j1), (i2, j2) in zip(anchors, anchors[1:]):
        k, mm = i2-i1-1, j2-j1-1
        if k <= 0: continue
        if mm >= k:
            for t in range(1, k+1):
                j = j1 + max(1, min(mm, round(t*(mm+1)/(k+1))))
                out[i1+t] = (osm_seq[j], 'order')
        elif line:
            a1, a2 = arc_pos(line, osm_seq[j1]), arc_pos(line, osm_seq[j2])
            if a2 <= a1: continue
            for t in range(1, k+1):
                lon, lat = point_at(line, a1 + t*(a2-a1)/(k+1))
                out[i1+t] = ({'id': None, 'name': '', 'lat': lat, 'lon': lon}, 'order')
    return out

def _kxy(lat): return 111320*math.cos(math.radians(lat)), 110540
def _proj(p, a, b):
    kx, ky = _kxy(p[1]); px, py = (p[0]-a[0])*kx, (p[1]-a[1])*ky; bx, by = (b[0]-a[0])*kx, (b[1]-a[1])*ky
    L = bx*bx+by*by; t = 0 if L == 0 else max(0, min(1, (px*bx+py*by)/L))
    return math.hypot(px-t*bx, py-t*by), t, math.sqrt(L)
def line_dist(line, p):
    return min(_proj(p, a, b)[0] for a, b in zip(line, line[1:])) if len(line) > 1 else float('inf')
def arc_pos(line, o):
    p = (o['lon'], o['lat']); best = None; acc = 0
    for a, b in zip(line, line[1:]):
        d, t, L = _proj(p, a, b)
        if best is None or d < best[0]: best = (d, acc + t*L)
        acc += L
    return best[1]
def point_at(line, s):
    acc = 0
    for a, b in zip(line, line[1:]):
        L = _proj(b, a, b)[2] if False else hav(a, b)
        if acc + L >= s:
            t = 0 if L == 0 else (s-acc)/L
            return a[0]+t*(b[0]-a[0]), a[1]+t*(b[1]-a[1])
        acc += L
    return line[-1]

cands = collections.defaultdict(list)
for r in our_routes:
    rls = by_ref.get(r['id'].rstrip('b'))
    if not rls: continue
    our_names = [[stop_by_id[c['stop_id']]['name']] + stop_by_id[c['stop_id']].get('aliases', []) for c in r['stops']]
    for rel in rls:
        seq = plat_seq(rel)
        if not seq: continue
        f0 = max(name_match(x, seq[0]['name']) for x in our_names[0]) if seq[0]['name'] else 0
        l0 = max(name_match(x, seq[-1]['name']) for x in our_names[0]) if seq[-1]['name'] else 0
        if l0 > f0: seq = seq[::-1]
        line = longest(shape_parts(rel))
        if l0 > f0: line = line[::-1]
        for i, (o, kind) in align(our_names, seq, line if len(line) > 1 else None).items():
            cands[r['stops'][i]['stop_id']].append((kind, o))

matched = {}; how = collections.Counter()
for s in our_stops:
    c = cands.get(s['id'], [])
    for kind in ('name', 'order'):
        pts = [o for k, o in c if k == kind]
        if not pts: continue
        rep, grp = cluster(pts)
        if len(grp)*2 >= len(pts):
            matched[s['id']] = (rep, kind); how[kind] += 1
            break
        how[f'{kind}-conflict'] += 1

for s in our_stops:
    if s['id'] in matched: continue
    if generic(s['name']): how['unmatched-generic'] += 1; continue
    pts = []
    for n in [s['name']] + s.get('aliases', []): pts += pool_by_key.get(key(n), [])
    if not pts: how['unmatched'] += 1; continue
    rep, grp = cluster(pts)
    if len(grp) == len(pts):
        matched[s['id']] = (rep, 'pool'); how['pool'] += 1
    else:
        how['pool-ambiguous'] += 1

route_lines = {}
for r in our_routes:
    rls = by_ref.get(r['id'].rstrip('b'))
    if rls: route_lines[r['id']] = [p for x in rls for p in shape_parts(x)]
rejected = 0
for r in our_routes:
    lines = route_lines.get(r['id'])
    if not lines: continue
    for c in r['stops']:
        sid = c['stop_id']
        if sid not in matched: continue
        rep, kind = matched[sid]
        if parts_dist(lines, (rep['lon'], rep['lat'])) > 150:
            del matched[sid]; rejected += 1; how[kind] -= 1; how['rejected-off-route'] += 1
print('stop matching:', dict(how), '| matched', len(matched), '/', len(our_stops))

new_stops = []
for s in our_stops:
    t = dict(s)
    if s['id'] in matched:
        rep, kind = matched[s['id']]
        t['lat'] = round(rep['lat'], 6); t['lon'] = round(rep['lon'], 6)
        if kind in ('name', 'pool') and rep.get('id'): t['osm_node_id'] = rep['id']
        t['coord_match'] = 'name' if kind in ('name', 'pool') else 'order'
    new_stops.append(t)

ours_refs = {r['id'].rstrip('b') for r in our_routes}
next_id = max(int(s['id'].split('-')[1]) for s in our_stops) + 1
key_to_id = {}
for s in new_stops:
    for n in [s['name']] + s.get('aliases', []): key_to_id[key(n)] = s['id']
new_routes = []
added_stops = []
routes_of = collections.defaultdict(list)
for r in our_routes:
    for c in r['stops']: routes_of[c['stop_id']].append(r['id'])
for ref in sorted(set(by_ref) - ours_refs, key=int):
    rls = by_ref[ref]
    prim = max(rls, key=lambda r: len(rel_stops(r)))
    seq = rel_stops(prim)
    prim_parts = shape_parts(prim)
    calls = []
    for o in seq:
        k = key(o['name'])
        sid = key_to_id.get(k)
        if not sid and not generic(o['name']):
            hits = [s for s in new_stops if s['id'] in stop_by_id and not generic(s['name']) and len(tokens(s['name']) - STOPWORDS) >= 2
                    and max(name_match(o['name'], n) for n in [s['name']] + s.get('aliases', [])) >= 2
                    and ('lat' not in s or hav((s['lon'], s['lat']), (o['lon'], o['lat'])) <= 300)
                    and any(parts_dist(route_lines[rid], (o['lon'], o['lat'])) <= 300 for rid in routes_of[s['id']] if rid in route_lines)]
            if len(hits) == 1:
                sid = hits[0]['id']; key_to_id[k] = sid
                if 'lat' not in hits[0]:
                    hits[0].update({'lat': round(o['lat'], 6), 'lon': round(o['lon'], 6), 'coord_match': 'name', 'osm_node_id': o['id']}); how['name-via-osm-route'] += 1
        if not sid:
            sid = f'BS-{next_id:03d}'; next_id += 1
            rec = {'id': sid, 'name': o['name'], 'lat': round(o['lat'], 6), 'lon': round(o['lon'], 6), 'coord_match': 'name', 'osm_node_id': o['id']}
            new_stops.append(rec); added_stops.append(rec); key_to_id[k] = sid
        if calls and calls[-1]['stop_id'] == sid: continue
        rec = next(x for x in new_stops if x['id'] == sid)
        if 'lat' in rec and prim_parts and parts_dist(prim_parts, (rec['lon'], rec['lat'])) > 300:
            how['osm-route-call-off-route'] += 1; continue
        calls.append({'order': len(calls)+1, 'stop_id': sid, 'name': stop_by_id.get(sid, {}).get('name') or next(s['name'] for s in new_stops if s['id'] == sid)})
    if len(calls) < 2: print('skip route', ref, 'too few named stops'); continue
    fa_num = ''.join(FA[int(c)] for c in ref)
    new_routes.append({'id': ref, 'code': ref, 'name': f'خط {fa_num}', 'name_en': f'Route {ref}',
                       'from': calls[0]['name'], 'to': calls[-1]['name'], 'stop_count': len(calls), 'stops': calls,
                       'source': 'osm', 'osm_relation_ids': [r['id'] for r in rls]})
print('osm-route drops:', how['osm-route-call-off-route']); print('OSM-only routes added:', [r['id'] for r in new_routes], '| new stops:', len(added_stops))

all_routes = [dict(r, source=r.get('source', 'operator')) for r in our_routes] + new_routes
shapes = []
for r in all_routes:
    ref = r['id'].rstrip('b')
    rls = by_ref.get(ref)
    if not rls: continue
    if 'osm_relation_ids' not in r: r['osm_relation_ids'] = [x['id'] for x in rls]
    first_key = key(r['stops'][0]['name'])
    for rel in rls:
        parts = shape_parts(rel)
        if not parts: continue
        seq = rel_stops(rel)
        fwd = bool(seq) and name_match(seq[0]['name'], r['stops'][0]['name']) > 0
        if len(rls) == 1: fwd = True
        shapes.append({'route_id': r['id'], 'osm_relation_id': rel['id'], 'direction': 'forward' if fwd else 'backward',
                       'from': rel['tags'].get('from', ''), 'to': rel['tags'].get('to', ''),
                       'length_km': parts_length_km(parts), 'parts': [[[round(x, 6), round(y, 6)] for x, y in p] for p in parts]})
byr = collections.defaultdict(list)
for s in shapes: byr[s['route_id']].append(s)
for rid, ss in byr.items():
    if len(ss) == 2 and ss[0]['direction'] == ss[1]['direction']:
        ss[1]['direction'] = 'backward' if ss[0]['direction'] == 'forward' else 'forward'
for r in all_routes:
    ss = byr.get(r['id'])
    if ss:
        f = [s for s in ss if s['direction'] == 'forward'] or ss
        r['length_km'] = f[0]['length_km']
print('shapes:', len(shapes), 'routes with geometry:', len(byr), 'points:', sum(len(p) for s in shapes for p in s['parts']), 'broken shapes:', sum(1 for s in shapes if len(s['parts']) > 1))

today = '2026-09-11'
stops_out = dict(stops_doc); stops_out['last_updated'] = today
stops_out['notes'] = [n for n in stops_doc['notes'] if not n.startswith('No coordinates')] + [
    'lat/lon and osm_node_id come from the matching OpenStreetMap bus stop node (platform beside the road, or the nearest of the two directions\' platforms). A stop without them was not matched to OSM yet.',
    'Stops BS-660 onward exist only in OpenStreetMap: they were added with the OSM-only routes and carry the OSM spelling.']
stops_out['stops'] = new_stops
routes_out = dict(routes_doc); routes_out['last_updated'] = today
routes_out['notes'] = routes_doc['notes'] + [
    'source is "operator" for routes transcribed from the published table and "osm" for routes that exist only in OpenStreetMap; an OSM route\'s stop list is the OSM relation\'s named platforms in order.',
    'osm_relation_ids are the OpenStreetMap route relations (one per direction) the geometry in busGeometry.json was taken from; length_km is the forward direction\'s length.']
routes_out['routes'] = all_routes
geom_out = {'source': 'OpenStreetMap route=bus relations for Shiraz', 'source_en': 'OpenStreetMap bus route relations (ODbL)', 'last_updated': today,
            'notes': ['One shape per route direction, ways chained in relation order and simplified (Douglas-Peucker, ~4 m). parts is a list of polylines of [lon, lat]; a shape has more than one part where the OSM relation has a gap, so no straight line is drawn across it.',
                      'direction is "forward" when the relation runs from the route\'s first listed stop, "backward" otherwise.'],
            'shapes': shapes}
json.dump(stops_out, open(f'{OUT}/busStops.json', 'w'), ensure_ascii=False, indent=2)
json.dump(routes_out, open(f'{OUT}/busRoutes.json', 'w'), ensure_ascii=False, indent=2)
json.dump(geom_out, open(f'{OUT}/busGeometry.json', 'w'), ensure_ascii=False, separators=(',', ':'))
print('sizes:', {f: os.path.getsize(f'{OUT}/{f}') for f in os.listdir(OUT)})

unm = [s for s in our_stops if s['id'] not in matched]
print('\nunmatched sample:', [s['name'] for s in unm[:40]])
far = 0
for r in our_routes:
    prev = None
    for c in r['stops']:
        s = next(x for x in new_stops if x['id'] == c['stop_id'])
        if 'lat' in s:
            if prev and hav((prev['lon'], prev['lat']), (s['lon'], s['lat'])) > 4000: far += 1; print('  far hop', r['id'], prev['name'], '->', s['name'])
            prev = s
print('far hops:', far)
