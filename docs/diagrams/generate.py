"""Draw docs/*.excalidraw from ai-routing.json.

Usage: python3 docs/diagrams/generate.py [folder for SVG previews]
To change a model, edit ai-routing.json and run this again. Edits made by hand
in the .excalidraw files are overwritten.
"""
import html, json, sys
from pathlib import Path
HERE = Path(__file__).resolve().parent
OUT = HERE.parent
PRE = sys.argv[1] if len(sys.argv) > 1 else None
ROUTING = json.loads((HERE / 'ai-routing.json').read_text())
MODELS, JOBS = ROUTING['models'], ROUTING['jobs']
JOB_NAMES = {'first_read': 'first read', 'fraud_signals': 'fraud signals', 'caller_pdf': "callers' PDFs", 'bank_policy_pdf': 'bank policy PDFs', 'bangla_reply': 'Bangla replies', 'english_reply': 'English replies', 'bank_report': 'bank reports', 'fallback': 'fallback'}
if set(JOBS) != set(JOB_NAMES):
    sys.exit(f'ai-routing.json must have exactly these jobs: {", ".join(JOB_NAMES)}')
if not set(JOBS.values()) <= set(MODELS):
    sys.exit('ai-routing.json: a job names a model that is not in "models"')
def name(job): return MODELS[JOBS[job]]['name']
def color(job): return MODELS[JOBS[job]]['color']
COL={'go':('#b2f2bb','#2f9e44'),'ext':('#e9ecef','#495057'),'db':('#ffec99','#e67700'),
'orange':('#ffd8a8','#d9480f'),'blue':('#a5d8ff','#1971c2'),'violet':('#d0bfff','#6741d9'),'pink':('#fcc2d7','#c2255c'),'none':('transparent','#868e96')}
class D:
    def __init__(s): s.e=[]; s.b={}; s.n=0
    def base(s,t,x,y,w,h,**k):
        s.n+=1
        d=dict(id=k.pop('id',f'e{s.n}'),type=t,x=x,y=y,width=w,height=h,angle=0,strokeColor='#1e1e1e',backgroundColor='transparent',fillStyle='solid',strokeWidth=2,strokeStyle='solid',roughness=1,opacity=100,groupIds=[],frameId=None,roundness=None,seed=1000+s.n,version=1,versionNonce=2000+s.n,isDeleted=False,boundElements=[],updated=1,link=None,locked=False)
        d.update(k); s.e.append(d); return d
    def text(s,x,y,t,size=18,align='left',color='#1e1e1e',cid=None,w=None):
        L=t.split('\n'); ww=w or max(map(len,L))*size*.55; h=len(L)*size*1.25
        if align=='center': x-=ww/2
        return s.base('text',x,y,ww,h,strokeColor=color,text=t,originalText=t,fontSize=size,fontFamily=5,textAlign=align,verticalAlign='middle' if cid else 'top',containerId=cid,lineHeight=1.25,autoResize=True)
    def box(s,i,x,y,w,h,t,c,size=18):
        bg,st=COL[c]; r=s.base('rectangle',x,y,w,h,id=i,backgroundColor=bg,strokeColor=st,roundness={'type':3}); s.b[i]=r
        L=t.split('\n'); tw=max(map(len,L))*size*.55; th=len(L)*size*1.25
        while size>10 and (tw>w-10 or th>h-10): size-=1; tw=max(map(len,L))*size*.55; th=len(L)*size*1.25
        q=s.text(x+w/2,y+h/2-th/2,t,size,'center',cid=i); r['boundElements'].append(dict(type='text',id=q['id']))
    def zone(s,x,y,w,h,t):
        s.base('rectangle',x,y,w,h,strokeColor='#868e96',strokeStyle='dashed',roundness={'type':3}); s.text(x+16,y+12,t,20,color='#495057')
    def arr(s,a,b,pts,label=None,lp=None,both=False,dash=False):
        x,y=pts[0]; P=[[p-x,q-y] for p,q in pts]; xs=[p[0] for p in P]; ys=[p[1] for p in P]
        def bind(i,p):
            r=s.b[i]; return dict(elementId=i,focus=0,gap=4) if len(pts)==2 and abs(p[1]-(r['y']+r['height']/2))<1 else None
        r=s.base('arrow',x,y,max(xs)-min(xs),max(ys)-min(ys),points=P,lastCommittedPoint=None,startBinding=bind(a,pts[0]),endBinding=bind(b,pts[-1]),startArrowhead='arrow' if both else None,endArrowhead='arrow',elbowed=False,strokeStyle='dashed' if dash else 'solid')
        for i,k in((a,'startBinding'),(b,'endBinding')):
            if r[k]: s.b[i]['boundElements'].append(dict(type='arrow',id=r['id']))
        if label: s.text(lp[0],lp[1],label,16,'center','#495057')
    def save(s,name):
        json.dump(dict(type='excalidraw',version=2,source='https://excalidraw.com',elements=s.e,appState=dict(viewBackgroundColor='#ffffff',gridSize=None),files={}),open(f'{OUT}/{name}.excalidraw','w'),ensure_ascii=False,indent=1)
        if not PRE: return
        W=max(e['x']+e['width'] for e in s.e)+40; H=max(e['y']+e['height'] for e in s.e)+40
        o=[f'<svg xmlns="http://www.w3.org/2000/svg" width="{W:.0f}" height="{H:.0f}"><defs><marker id="a" markerWidth="10" markerHeight="10" refX="8" refY="4" orient="auto-start-reverse"><path d="M0 0L8 4L0 8" fill="none" stroke="#000"/></marker></defs><rect width="100%" height="100%" fill="white"/>']
        for e in s.e:
            da=' stroke-dasharray="8 6"' if e['strokeStyle']=='dashed' else ''
            if e['type']=='rectangle': o.append(f'<rect x="{e["x"]}" y="{e["y"]}" width="{e["width"]}" height="{e["height"]}" rx="12" fill="{e["backgroundColor"].replace("transparent","none")}" stroke="{e["strokeColor"]}" stroke-width="2"{da}/>')
            elif e['type']=='arrow': o.append('<polyline points="'+' '.join(f'{e["x"]+p},{e["y"]+q}' for p,q in e['points'])+f'" fill="none" stroke="#000" stroke-width="2" marker-end="url(#a)"{da}'+(' marker-start="url(#a)"' if e['startArrowhead'] else '')+'/>')
            else:
                c=e['textAlign']=='center'
                for i,l in enumerate(e['text'].split('\n')): o.append(f'<text x="{e["x"]+(e["width"]/2 if c else 0)}" y="{e["y"]+(i+.85)*e["fontSize"]*1.25}" font-family="Comic Neue,DejaVu Sans" font-size="{e["fontSize"]*.92}" text-anchor="{"middle" if c else "start"}" fill="{e["strokeColor"]}">{html.escape(l)}</text>')
        open(f'{PRE}/{name}.svg','w').write('\n'.join(o)+'</svg>')

d=D()
d.text(40,20,'Golden Hour: system architecture',32)
d.text(620,32,ROUTING['status'],18,color='#c92a2a')
d.zone(340,90,1160,800,'Render: one Go service (green) + PostgreSQL')
d.box('off',40,180,220,90,'Bank officer','ext'); d.box('adm',40,350,220,90,'Our admin','ext')
d.box('city',40,690,220,120,'Byte City\nTest Runner or\nEvaluator','ext')
d.box('por',400,180,210,260,'Portal\nReact + its API\n\nCases, timeline,\nnotices, LLM cost','go')
d.box('ev',400,690,210,120,'POST /events\ncheck key, save,\nthen answer 200','go')
d.box('db',710,180,190,630,'PostgreSQL\n\nevents + jobs\n\ncases + steps\n\ndecisions\n\nactions + freezes\n\npolicy rules\n\nLLM calls + cost','db')
for i,(k,t) in enumerate([('wk','Case workers\none at a time per case'),('un','Understand\nclaims only'),('inv','Investigate\nlook up, trace money'),('pol','Policy\nrules in force, evidence'),('dec','Decide\nplain Go rules'),('act','Act\nsave intent, call, save')]):
    d.box(k,990,180+110*i,240,80,t,'go',16)
    if i: d.arr(p,k,[(1110,180+110*i-30),(1110,180+110*i)])
    p=k
d.box('llm',1330,290,140,520,'LLM adapter\n\npicks the\nmodel,\nchecks the\noutput,\nfalls back,\nrecords cost','go',16)
d.zone(1580,90,320,800,'AI models (read and write only)')
used=[k for k in MODELS if k in JOBS.values()]
step=520/len(used)
for i,k in enumerate(used):
    jobs=[JOB_NAMES[j] for j in JOBS if JOBS[j]==k]
    lines=[', '.join(jobs[n:n+2]) for n in range(0,len(jobs),2)]
    y=290+step*i; h=min(step-20,110)
    d.box('m'+k,1600,y,280,h,'\n'.join([MODELS[k]['name']]+lines),MODELS[k]['color'],16)
    d.arr('llm','m'+k,[(1474,y+h/2),(1596,y+h/2)],both=True)
d.arr('off','por',[(264,225),(396,225)]); d.arr('adm','por',[(264,395),(396,395)])
d.arr('por','db',[(614,310),(706,310)],both=True)
d.arr('city','ev',[(264,750),(396,750)],'events',(300,722))
d.arr('ev','db',[(614,750),(706,750)],'save',(660,722))
d.arr('db','wk',[(904,220),(986,220)],'take job',(945,192))
d.arr('dec','db',[(986,660),(904,660)]); d.arr('act','db',[(986,770),(904,770)],both=True)
d.arr('un','llm',[(1234,330),(1326,330)],'messages,\nPDFs',(1280,284),both=True)
d.arr('pol','llm',[(1234,550),(1326,550)],'bank\nPDFs',(1280,504),both=True)
d.arr('act','llm',[(1234,770),(1326,770)],'write\nreplies',(1280,724),both=True)
d.arr('act','city',[(1110,814),(1110,930),(150,930),(150,814)],'City API: look up, ask, freeze, release, close (used by Investigate and Act)',(640,900+38),both=True)
d.text(40,980,'Models return claims and text. Go code decides and authorises every action.',20)
d.save('system-architecture')

d=D()
d.text(40,20,'Golden Hour: AI workflow',32)
d.text(440,32,ROUTING['status'],18,color='#c92a2a')
d.text(40,66,'Green = Go code. Other colours = AI models. Models only read and write; Go decides.',20,color='#495057')
d.box('msg',40,320,220,100,'Message from a caller\ntext, sometimes a PDF','ext',16)
d.box('lib',40,720,220,100,'Bank policy PDFs','ext')
d.box('h1',360,300,250,140,name('first_read')+'\nFirst read (low latency)\n\nlanguage, kind of matter,\nroute',color('first_read'),16)
d.box('m',800,170,280,110,name('fraud_signals')+'\nFraud detection\nsignals + claims as JSON',color('fraud_signals'))
d.box('l1',800,460,280,110,name('caller_pdf')+'\nRead the caller\'s PDF\nclaims as JSON',color('caller_pdf'))
d.box('l2',800,715,280,110,name('bank_policy_pdf')+'\nRead bank policy\nrules as JSON with quotes',color('bank_policy_pdf'))
d.box('val',1210,170,220,655,'Validate\n\nJSON matches schema\n\nquoted words are\nin the source\n\nids have a known form\n\namounts are whole,\npositive Taka','go')
E=[('inv','Investigate\nCity records, money trace'),('pol','Policy\nrules in force, evidence'),('dec','Decide\nplain Go rules'),('act','Act\nsave intent, call City')]
for i,(k,t) in enumerate(E):
    y=170+180*i; d.box(k,1560,y,260,110,t,'go')
    if i: d.arr(p,k,[(1690,y-66),(1690,y-4)])
    p=k
d.box('g',1990,350,270,110,name('bangla_reply')+'\nBangla and\nBanglish replies',color('bangla_reply'))
d.box('h2',1990,530,270,110,name('english_reply')+'\nEnglish replies',color('english_reply'))
d.box('h3',1990,710,270,110,name('bank_report')+'\nBank reports',color('bank_report'))
d.box('chk',2370,350,250,470,'Check the text\n\nonly approved ids\nand amounts,\notherwise use a\nfixed template\n\nthen send through\nthe City API','go')
d.arr('msg','h1',[(264,370),(356,370)]); d.arr('lib','l2',[(264,770),(796,770)])
d.arr('h1','m',[(614,330),(796,225)],'possible fraud',(680,235))
d.arr('h1','val',[(614,370),(1206,370)],'other matters: claims as JSON',(940,342))
d.arr('h1','l1',[(614,410),(796,515)],'PDF attached',(670,480))
for k,y in(('m',225),('l1',515),('l2',770)): d.arr(k,'val',[(1084,y),(1206,y)])
d.arr('val','inv',[(1434,225),(1556,225)],'claims',(1495,197)); d.arr('val','pol',[(1434,405),(1556,405)],'rules',(1495,377))
d.arr('dec','g',[(1824,565),(1986,405)],'approved facts',(1880,420)); d.arr('dec','h2',[(1824,585),(1986,585)]); d.arr('dec','h3',[(1824,605),(1986,765)])
for k,y in(('g',405),('h2',585),('h3',765)): d.arr(k,'chk',[(2264,y),(2366,y)])
d.zone(40,900,2580,210,'When a model call fails')
d.box('f1',80,960,440,110,'Timeout, 429, 5xx, refusal\nor output that fails validation','ext')
d.box('f2',800,960,440,110,name('fallback')+', once\nsame prompt and schema',color('fallback'))
d.box('f3',1560,960,560,110,'Go reads ids and amounts by pattern, tries again later\nNo freeze rests on this alone','go')
d.arr('f1','f2',[(524,1015),(796,1015)],'every other model',(660,985),dash=True)
d.arr('f2','f3',[(1244,1015),(1556,1015)],'reading still fails',(1400,985),dash=True)
d.save('ai-workflow')
