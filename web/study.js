;(()=>{
const canvas=$('scene'),ctx=canvas.getContext('2d')
const fields={X:'east',Y:'north',Width:'wide',Depth:'deep',Height:'tall'}
let draft=[],active=-1,model,sequence=0,controller,delay,animation,drag,ground
let yaw,pitch,scale,heat=false,focus={X:0,Y:0}
const clock=i=>String(Math.floor(i/12)).padStart(2,'0')+':'+String(i%12*5).padStart(2,'0')
const limit=(n,min,max)=>Math.min(max,Math.max(min,n))
const mix=(a,b,t)=>({z:(a.z||0)*(1-t)+(b.z||0)*t,X:a.X+(b.X-a.X)*t,Y:a.Y+(b.Y-a.Y)*t})
function resetView(){
  focus={X:0,Y:0}
  yaw=-.48
  pitch=.82
  scale=1
  paint()
}
function rect(b){
  return [[-1,-1],[1,-1],[1,1],[-1,1]].map(([x,y])=>({X:b.X+x*b.Width/2,Y:b.Y+y*b.Depth/2}))
}
function hull(points){
  const turn=(a,b,c)=>(b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X)
  function half(list){
    const stack=[]
    for(const v of list){
      while(stack.length>=2&&turn(stack.at(-2),stack.at(-1),v)<=0)stack.pop()
      stack.push(v)
    }
    return stack.slice(0,-1)
  }
  points.sort((a,b)=>a.X-b.X||a.Y-b.Y)
  return half(points).concat(half(points.reverse()))
}

// Orthographic camera: world coordinates are east, north and height in metres.
function paint(){
  if(!model||!$('study').open)return
  const w=canvas.clientWidth,h=canvas.clientHeight
  const ratio=Math.min(2,devicePixelRatio||1)
  if(canvas.width!==Math.round(w*ratio)||canvas.height!==Math.round(h*ratio)){
    canvas.width=Math.round(w*ratio);canvas.height=Math.round(h*ratio)
  }
  ctx.setTransform(ratio,0,0,ratio,0,0)
  const frame=model.Frames[+$('clock').value]
  const day=frame.Up>0
  const cx=w/2,cy=h*.56
  const cos=Math.cos(yaw),sin=Math.sin(yaw),tilt=Math.sin(pitch),rise=Math.cos(pitch)
  const radius=Math.max(...model.Boundary.map(v=>Math.hypot(v.X,v.Y)),1)
  const unit=Math.min(w*.37,h*.39)*scale/radius
  const depth=p=>p.X*sin+p.Y*cos
  function screen(p,z=0){
    return [cx+unit*((p.X-focus.X)*cos-(p.Y-focus.Y)*sin),cy-unit*((depth(p)-depth(focus))*tilt+z*rise)]
  }
  ground=(x,y)=>{
    const a=(x-cx)/unit,b=(cy-y)/unit/tilt
    return {X:focus.X+a*cos+b*sin,Y:focus.Y+b*cos-a*sin}
  }
  function path(points,z=0){
    ctx.beginPath()
    for(const p of points)ctx.lineTo(...screen(p,p.z??z))
    ctx.closePath()
  }
  function surface(points,color,edge,z=0){
    path(points,z)
    ctx.fillStyle=color;ctx.fill()
    if(edge){ctx.strokeStyle=edge;ctx.lineWidth=1;ctx.stroke()}
  }
  function line(a,b,color,z=0,width=1){
    ctx.beginPath();ctx.moveTo(...screen(a,a.z??z));ctx.lineTo(...screen(b,b.z??z))
    ctx.strokeStyle=color;ctx.lineWidth=width;ctx.stroke()
  }
  function dot(x,y,r,color){
    ctx.beginPath();ctx.arc(x,y,r,0,Math.PI*2);ctx.fillStyle=color;ctx.fill()
  }
  function prism(base,bottom,top,colors,cap,edge){
    for(let i=0;i<base.length;i++){
      const a=base[i],b=base[(i+1)%base.length]
      if(screen(b)[0]<screen(a)[0])continue
      surface([{...a,z:bottom},{...b,z:bottom},{...b,z:top},{...a,z:top}],colors[i%2],edge)
    }
    surface(base,cap,edge,top)
  }
  const sky=ctx.createLinearGradient(0,0,0,h)
  sky.addColorStop(0,day?'#174b54':'#091726')
  sky.addColorStop(1,day?'#082a34':'#132d3d')
  ctx.fillStyle=sky;ctx.fillRect(0,0,w,h)
  const grid=10**Math.round(Math.log10(35/unit))
  const reach=grid*34+Math.hypot(focus.X,focus.Y)
  for(let i=-34;i<=34;i++){
    const color=i?'#b8e3dd14':'#c5fff735'
    line({X:(i+Math.round(focus.X/grid))*grid,Y:-reach},{X:(i+Math.round(focus.X/grid))*grid,Y:reach},color,-.4)
    line({X:-reach,Y:(i+Math.round(focus.Y/grid))*grid},{X:reach,Y:(i+Math.round(focus.Y/grid))*grid},color,-.4)
  }
  const ring=Math.min(w*.43,h*.435)
  ctx.strokeStyle='#b8e3dd48';ctx.beginPath()
  ctx.ellipse(cx,cy,ring,ring*tilt,0,0,2*Math.PI);ctx.stroke()
  ctx.textAlign='center';ctx.font='bold 12px Arial'
  for(const [i,label] of ['N','E','S','W'].entries()){
    const phi=i*Math.PI/2-yaw
    ctx.fillStyle=i?'#c2e9dd':'#ffce77'
    ctx.fillText(label,cx+Math.sin(phi)*(ring+12),cy-Math.cos(phi)*(ring+12)*tilt+4)
  }
  const site=model.Boundary
  surface(site,'#08222a',null,-.45)
  surface(site,day?'#83aa9a':'#496472','#d5edd7',-.19)
  surface(site,day?'#b3cbbd':'#637d87','#e9faf2',-.09)
  const panels=model.Panels.map((panel,index)=>({
    index, corners:panel.map((p,j)=>({...p,z:j<2?0:model.Rise}))
  })).sort((a,b)=>depth(b.corners[0])-depth(a.corners[0]))
  if(day&&!heat){
    ctx.save()
    ctx.beginPath()
    function cast(points){
      ctx.moveTo(...screen(points[0]))
      for(const pt of points)ctx.lineTo(...screen(pt))
      ctx.closePath()
    }
    function project(p,height){
      const length=height/Math.max(.00001,frame.Up)
      return {X:p.X-frame.East*length,Y:p.Y-frame.North*length}
    }
    for(const b of draft){
      const base=rect(b)
      cast(hull([...base,...base.map(p=>project(p,b.Height))]))
    }
    if(model.Rise>0){
      for(const {corners} of panels)cast(hull(corners.map(p=>project(p,p.z))))
    }
    ctx.fillStyle='rgba(2,13,35,.52)';ctx.fill()
    ctx.restore()
  }
  for(const {index,corners} of panels){
    const [a,b,c,d]=corners
    const base=heat?'hsl('+(178-174*model.exposure[index])+' 69% 39%)':day?'#185c87':'#163b54'
    if(model.Rise>0){
      for(const v of [c,d])line({...v,z:-.09},v,'#435963',0,2)
      for(let j=0;j<4;j++){
        const p=corners[j],q=corners[(j+1)%4]
        surface([p,q,{...q,z:q.z-.06},{...p,z:p.z-.06}],'#617886')
      }
      surface(corners,base,'#d4e6f0')
    }else prism(corners,-.09,0,['#234154','#122c40'],base,'#d4e6f0')
    for(let k=1;k<6;k++){
      line(mix(a,d,k/6),mix(b,c,k/6),'#aae1ff85',0,.6)
      if(k<3)line(mix(a,b,k/3),mix(d,c,k/3),'#a6dcff83',0,.7)
    }
    if(day&&!heat){
      const cell=(x,y)=>mix(mix(a,b,x/4),mix(d,c,x/4),y/4)
      for(let k=0;k<16;k++){
        const bit=1<<k,x=k%4,y=Math.floor(k/4)
        const box=frame.BlockMask[index]&bit
        if(box||(frame.RowMask[index]&bit)){
          surface([cell(x,y),cell(x+1,y),cell(x+1,y+1),cell(x,y+1)],box?'#020d23bb':'#6d38becc')
        }
      }
    }
    if(heat&&unit*Math.hypot(b.X-a.X,b.Y-a.Y)*tilt>25){
      ctx.fillStyle='white';ctx.font='bold 11px Arial'
      ctx.fillText(Math.round(100*model.exposure[index])+'%',...screen(mix(a,c,.5),model.Rise/2))
    }
  }
  for(const b of [...draft].sort((a,b)=>depth(b)-depth(a))){
    const focus=b===draft[active]
    prism(rect(b),-.1,b.Height,focus?['#a76532','#77452b']:['#526671','#3b5055'],focus?'#ffbf6a':'#a6c4ca',focus?'#ffda92':'#c6d9dc')
  }
  function sunPoint(f){
    return [cx+ring*(f.East*cos-f.North*sin),cy-ring*((f.East*sin+f.North*cos)*tilt+f.Up*rise)]
  }
  model.Frames.forEach((f,i)=>{
    if(f.Up>0&&i%3===0)dot(...sunPoint(f),i%12?1.55:2.6,'#ffd57fbb')
  })
  if(day){
    const [x,y]=sunPoint(frame)
    dot(x,y,24,'#ffc75228');dot(x,y,16,'#ffc75266');dot(x,y,10,'#ffe189')
  }
  const elevation=Math.asin(limit(frame.Up,-1,1))*180/Math.PI
  const azimuth=(Math.atan2(frame.East,frame.North)*180/Math.PI+360)%360
  $('solarAngles').textContent=(day?'Sun':'Night')+' · Alt '+elevation.toFixed(1)+'° · Az '+azimuth.toFixed(1)+'°'
  $('localTime').textContent=clock(+$('clock').value)
  const shade=frame.Shade.reduce((a,b)=>a+b,0)/frame.Shade.length
  $('shadeNow').textContent=day?(shade*100).toFixed(1)+'% shaded':'Sun below horizon'
  $('panelCount').textContent=frame.Shade.filter(v=>v>0).length+' of '+frame.Shade.length+' panels in shade'
}
function stop(){
  clearInterval(animation);animation=null;$('play').textContent='▶ Play'
}
$('play').onclick=()=>{
  if(animation)return stop()
  $('play').textContent='Ⅱ Pause'
  animation=setInterval(()=>{$('clock').value=(+$('clock').value+1)%288;paint()},75)
}
$('clock').oninput=()=>{stop();paint()}
$('heat').onclick=()=>{
  heat=!heat
  $('heat').setAttribute('aria-pressed',heat)
  $('heatInfo').hidden=!heat
  paint()
}
$('above').onclick=()=>{yaw=0;pitch=Math.PI/2;paint()}
$('homeView').onclick=resetView
$('fitArray').onclick=()=>{
  if(!model)return
  const pts=model.Panels.flat()
  const extent=k=>[Math.min(...pts.map(p=>p[k])),Math.max(...pts.map(p=>p[k]))]
  const [x0,x1]=extent('X'),[y0,y1]=extent('Y')
  focus={X:(x0+x1)/2,Y:(y0+y1)/2}
  scale=Math.max(...model.Boundary.map(v=>Math.hypot(v.X,v.Y)),1)/Math.max(1,Math.hypot(x1-x0,y1-y0)/2)
  paint()
}
function zoomScene(factor){scale=limit(scale*factor,.1,3000);paint()}
$('closer').onclick=()=>zoomScene(1.4)
$('farther').onclick=()=>zoomScene(1/1.4)
canvas.onwheel=e=>{e.preventDefault();zoomScene(e.deltaY<0?1.15:1/1.15)}
canvas.onpointerdown=e=>{
  if(!e.isPrimary)return
  canvas.setPointerCapture(e.pointerId)
  drag={x:e.clientX,y:e.clientY,yaw,pitch}
}
canvas.onpointermove=e=>{
  if(!drag||!e.isPrimary)return
  const dx=e.clientX-drag.x,dy=e.clientY-drag.y
  if(Math.hypot(dx,dy)<4&&!drag.moved)return
  drag.moved=true
  yaw=drag.yaw+dx*.009
  pitch=limit(drag.pitch+dy*.008,.22,Math.PI/2)
  paint()
}
canvas.onpointerup=e=>{
  if(!drag||!e.isPrimary)return
  if(!drag.moved&&active>=0&&ground){
    const rect=canvas.getBoundingClientRect()
    const {X,Y}=ground(e.clientX-rect.left,e.clientY-rect.top)
    if(Math.max(Math.abs(X),Math.abs(Y))<=3000){
      Object.assign(draft[active],{X:+X.toFixed(2),Y:+Y.toFixed(2)})
      fillFields()
      refresh()
    }
  }
  drag=null
}
canvas.onpointercancel=()=>{drag=null}
new ResizeObserver(paint).observe(canvas)

function fillFields(){
  $('blockForm').hidden=$('obstacles').hidden=active<0
  $('addBlock').disabled=draft.length>=8
  $('obstacles').replaceChildren(...draft.map((b,i)=>new Option('Obstacle '+(i+1),i)))
  $('obstacles').selectedIndex=active
  if(active>=0)for(const [field,id] of Object.entries(fields))$(id).value=draft[active][field]
}
$('obstacles').onchange=()=>{active=$('obstacles').selectedIndex;fillFields();refresh()}
$('addBlock').onclick=()=>{
  if(active>=0&&!$('blockForm').reportValidity())return
  const north=(point?.Lat??cities[$('city').selectedIndex][0])<0
  const panels=model?.Panels.flat()||[]
  const sign=north?1:-1
  const edge=panels.length?Math.max(...panels.map(p=>sign*p.Y)):6
  const xs=panels.map(p=>p.X)
  const middle=xs.length?(Math.max(...xs)+Math.min(...xs))/2:0
  draft.push({X:+(middle+draft.length*5).toFixed(2),Y:sign*+(edge+2).toFixed(2),Width:5,Depth:1.5,Height:6})
  active=draft.length-1
  fillFields()
  refresh()
}
$('removeBlock').onclick=()=>{draft.splice(active,1);active=draft.length-1;fillFields();refresh()}
$('blockForm').onsubmit=e=>e.preventDefault()
$('blockForm').oninput=()=>{
  for(const [field,id] of Object.entries(fields))draft[active][field]=+$(id).value
  refresh()
}
$('studyDate').oninput=refresh
const controls=['tilt','azimuth','rowGap']
function readMount(){
  return {Tilt:+$('tilt').value,Azimuth:+$('azimuth').value,RowGap:+$('rowGap').value}
}
function setMount(m){
  $('tilt').value=m.Tilt??0
  $('azimuth').value=m.Azimuth??((point?.Lat??cities[$('city').selectedIndex][0])<0?0:180)
  $('rowGap').value=m.RowGap??0
}
function requestBody(){
  const data=params()
  data.Mount=readMount()
  data.Blocks=draft
  data.Day=1+($('studyDate').valueAsNumber-Date.UTC(2023,0,1))/86400000
  return JSON.stringify({Params:data,Panels:results[selected].Panels})
}
for(const id of controls)$(id).oninput=()=>refresh()
$('restoreMount').onclick=()=>{setMount(mount);refresh()}
$('optimize').onclick=async()=>{
  if(!model)return
  const id=++sequence
  const previous=readMount()
  stop()
  controller?.abort()
  controller=new AbortController()
  $('optimize').disabled=$('applyStudy').disabled=true
  $('comparison').textContent='Checking layouts and comparing annual output…'
  try{
    const response=await fetch('/api/v1/orientation',{method:'POST',signal:controller.signal,headers:{'Content-Type':'application/json'},body:requestBody()})
    if(!response.ok)throw Error('Search failed. Retry with a valid layout.')
    const {Best,Current,Candidates}=await response.json()
    if(id!==sequence)return
    const gain=Best.Net-Current.Net
    setMount(Best.Net>Current.Net?Best.Mount:previous)
    refresh(Candidates+' inclined options · '+fmt(Current.Net)+' → '+fmt(Best.Net)+' kWh/year (+'+gain.toFixed(1)+' kWh). Best tested at fixed panel count.')
  }catch(e){
    if(id===sequence){
      $('comparison').textContent=e.message
      $('optimize').disabled=$('applyStudy').disabled=false
    }
  }
}
function refresh(message){
  $('comparison').textContent=typeof message==='string'?message:''
  $('tiltValue').textContent=$('tilt').value+'°'
  $('azValue').textContent=Number((+$('azimuth').value).toFixed(2))+'°'
  $('gapValue').textContent=$('rowGap').value+' m'
  $('optimize').disabled=true

  stop()
  const id=++sequence
  clearTimeout(delay)
  controller?.abort()
  $('applyStudy').disabled=true
  $('play').disabled=true
  model=null
  $('scene').style.opacity='.35'
  $('heatInfo').textContent=''
  $('solarAngles').textContent=''
  $('season').replaceChildren()
  if(!$('studyDate').checkValidity()||draft.some(b=>Math.abs(b.X)>3000||Math.abs(b.Y)>3000||b.Width<.1||b.Width>100||b.Depth<.1||b.Depth>100||b.Height<.1||b.Height>150)||active>=0&&!$('blockForm').checkValidity()){
    $('shadeNumbers').textContent='Check date or dimensions.'
    return
  }
  $('shadeNumbers').textContent='Computing shadows…'
  delay=setTimeout(async()=>{
    controller=new AbortController()
    try{
      const response=await fetch('/api/v1/study',{method:'POST',signal:controller.signal,headers:{'Content-Type':'application/json'},body:requestBody()})
      if(!response.ok)throw Error(response.status===400?'Not enough space for this panel count. Reduce the gap, change angles or restore.':'Study unavailable. Check parameters or weather source.')
      const result=await response.json()
      if(id!==sequence)return
      model=result
      const fraction=model.Potential?100*model.Loss/model.Potential:0
      $('shadeNumbers').innerHTML='<b id="shadeNow"></b><div id="panelCount"></div><div>Annual loss · '+model.Loss.toFixed(1)+' kWh ('+fraction.toFixed(1)+'%)</div><div>Of which rows · '+model.RowLoss.toFixed(1)+' kWh</div><div>Net · '+fmt(model.Potential-model.Loss)+' kWh/year</div>'
      const maxLoss=Math.max(...model.MonthlyLoss,.001)
      model.MonthlyLoss.forEach((v,i)=>{
        const col=element($('season'),'span','')
        col.title=v.toFixed(1)+' kWh lost'
        element(col,'i','').style.height=Math.max(2,40*v/maxLoss)+'px'
        col.append('JFMAMJJASOND'[i])
      })
      const lit=model.Frames.map((f,i)=>f.Up>0?i:-1).filter(i=>i>=0)
      model.exposure=model.Panels.map((_,j)=>lit.reduce((sum,i)=>sum+model.Frames[i].Shade[j],0)/Math.max(lit.length,1))
      const worst=Math.max(...model.exposure)
      const peak=model.exposure.indexOf(worst)+1
      $('heatInfo').textContent=lit.length?'Average shade during daylight · Teal 0% → Red 100% · '+(worst?'Most shaded: panel '+peak+' ('+(100*worst).toFixed(1)+'%)':'No shade'):'No daylight for this date.'
      $('scene').style.opacity='1'
      $('sunHours').textContent=lit.length?'Daylight · '+(lit.length/12).toFixed(1)+' h':'Polar night'
      $('optimize').disabled=false
      $('play').disabled=false
      $('applyStudy').disabled=false
      paint()
    }catch(e){if(id===sequence)$('shadeNumbers').textContent=e.message}
  },120)
}
$('openStudy').onclick=()=>{
  heat=false
  $('heat').setAttribute('aria-pressed','false')
  $('heatInfo').hidden=true
  setMount(mount)
  draft=structuredClone(blocks)
  active=draft.length-1
  $('studyDate').value=$('date').value
  $('clock').value=144
  $('studyTitle').textContent=locationLabel(params())+' · '+names[selected]+' · '+results[selected].Panels+' panels · '+(footprint?'Traced site':'Illustrative 12 × 14 m site')+' · Fixed panel count in preview'
  $('study').showModal()
  fillFields()
  resetView()
  refresh()
}
$('closeStudy').onclick=()=>$('study').close()
$('study').onclose=()=>{
  sequence++;controller?.abort();clearTimeout(delay);stop()
  model=null;ground=null;drag=null
}
$('applyStudy').onclick=()=>{
  mount=readMount()
  blocks=structuredClone(draft)
  $('date').value=$('studyDate').value
  $('study').close()
  update()
}
})()
