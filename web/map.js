const el = id => document.getElementById(id)
const world = el('world')
const view = { x:0, y:0, zoom:1 }
let countries=[], places=[], pin, drag
const clamp = (x,limit) => Math.max(-limit,Math.min(limit,x))
const roundCoord = x => Number(x.toFixed(5))

function locationLabel(p) {
  if (!p.Location) return el('city').options[p.City].text
  const {Lat,Lon}=p.Location
  return Math.abs(Lat).toFixed(4)+(Lat<0?'°S':'°N')+' '+Math.abs(Lon).toFixed(4)+(Lon<0?'°W':'°E')
}

function currentPin() {
  const [lat,lon]=point?[point.Lat,point.Lon]:cities[el('city').selectedIndex]
  return {x:lon,y:-lat}
}

function refreshLocation() {
  if (point) el('city').selectedIndex=cities.length
  const pos=currentPin()
  const hours=point?point.Offset/60:2
  el('coordinates').textContent=[-pos.y,pos.x].join(', ')+' · UTC'+(hours>=0?'+':'')+hours
  el('sourceControls').hidden=!point
  el('source').value=point?.Historical?'era':'model'
  el('sourceInfo').textContent=point?.Historical
    ? 'Hourly radiation from the nearest ERA5 grid cell. Coordinates sent to Open-Meteo.'
    : 'Solar geometry with 55% transmission. No local weather. Select ERA5 to send coordinates to Open-Meteo.'
  draw(el('mini'),{x:0,y:0,zoom:1},pos)
}
el('source').onchange=()=>{
  point.Historical=el('source').value==='era'
  update()
}

function draw(canvas,v,pos) {
  const w=canvas.clientWidth,h=canvas.clientHeight
  if(!w||!h||!pos) return
  const ratio=Math.min(2,window.devicePixelRatio||1)
  canvas.width=w*ratio
  canvas.height=h*ratio
  const ctx=canvas.getContext('2d')
  ctx.scale(ratio,ratio)
  const scale=w/360*v.zoom
  ctx.save()
  ctx.translate(w/2-v.x*scale,h/2-v.y*scale)
  ctx.scale(scale,scale)
  ctx.lineWidth=.6/scale
  ctx.strokeStyle='#c8dfdb'
  ctx.beginPath()
  const step=v.zoom<4?30:v.zoom<16?10:1
  for(let i=-180;i<=180;i+=step){ctx.moveTo(i,-90);ctx.lineTo(i,90)}
  for(let j=-90;j<=90;j+=step){ctx.moveTo(-180,j);ctx.lineTo(180,j)}
  ctx.stroke()
  ctx.fillStyle='#bad6bd'
  ctx.strokeStyle='#78a796'
  for(const country of countries){
    ctx.fill(country.path,'evenodd')
    ctx.stroke(country.path)
  }
  ctx.restore()
  if(canvas===world){
    const labels=[]
    function label(name,lon,lat,city){
      const x=w/2+(lon-v.x)*scale,y=h/2+(-lat-v.y)*scale
      if(x<0||x>w||y<0||y>h)return
      ctx.font=city?'12px Arial':'bold 11px Arial'
      ctx.textAlign='center'
      const width=ctx.measureText(name).width/2+7
      if(x-width<0||x+width>w||y<17)return
      if(labels.some(a=>Math.abs(a.x-x)<width+a.width&&Math.abs(a.y-y)<20))return
      labels.push({x,y,width})
      ctx.fillStyle=city?'#16382f':'#48715e'
      if(city){ctx.beginPath();ctx.arc(x,y,2,0,Math.PI*2);ctx.fill()}
      ctx.strokeStyle='#eff7ee'
      ctx.lineWidth=2
      ctx.strokeText(name,x,y-5)
      ctx.fillText(name,x,y-5)
    }
    if(v.zoom>=3) for(const [name,,x,y] of places)label(name,x,y,true)
    for(const c of countries)if(c.rank<=v.zoom+1)label(c.name,c.lon,c.lat,false)
  }
  const x=w/2+(pos.x-v.x)*scale,y=h/2+(pos.y-v.y)*scale
  ctx.beginPath()
  ctx.arc(x,y,canvas===world?7:5,0,Math.PI*2)
  ctx.fillStyle='#f39b17'
  ctx.fill()
  ctx.strokeStyle='white'
  ctx.lineWidth=2
  ctx.stroke()
}
function repaint(){
  view.x=clamp(view.x,180-180/view.zoom)
  view.y=clamp(view.y,90-90/view.zoom)
  draw(world,view,pin)
}
function selectPin(x,y,focus=false){
  pin={x:roundCoord(clamp(x,180)),y:roundCoord(clamp(y,90))}
  el('lat').value=-pin.y
  el('lon').value=pin.x
  el('utc').value=Math.round(pin.x/15)
  if(focus)Object.assign(view,pin,{zoom:8})
  el('matches').replaceChildren()
  repaint()
}
el('preview').onclick=()=>{
  el('atlas').showModal()
  el('search').value=''
  Object.assign(view,{x:0,y:0,zoom:1})
  const pos=currentPin()
  selectPin(pos.x,pos.y)
  el('utc').value=point?point.Offset/60:2
}
el('closeMap').onclick=()=>el('atlas').close()
el('choose').onsubmit=e=>{
  e.preventDefault()
  const same = point && point.Lat===+el('lat').value && point.Lon===+el('lon').value
  if(!same){footprint=null;mount={};blocks=[]}
  point={Lat:+el('lat').value,Lon:+el('lon').value,Offset:+el('utc').value*60,Historical:Boolean(same && point.Historical)}
  el('atlas').close()
  update()
}
for(const id of ['lat','lon'])el(id).oninput=()=>{
  const x=el('lon').valueAsNumber,y=-el('lat').valueAsNumber
  if(!Number.isFinite(x+y))return
  pin={x,y}
  if(id==='lon')el('utc').value=Math.round(clamp(x,180)/15)
  Object.assign(view,pin)
  repaint()
}
function zoom(factor,anchor=pin){
  const next=Math.min(128,Math.max(1,view.zoom*factor))
  for(const k of ['x','y'])view[k]=anchor[k]+(view[k]-anchor[k])*view.zoom/next
  view.zoom=next
  repaint()
}
el('plus').onclick=()=>zoom(2)
el('minus').onclick=()=>zoom(.5)
el('fit').onclick=()=>zoom(0)
function coords(e){
  const rect=world.getBoundingClientRect()
  const scale=rect.width*view.zoom/360
  return {x:view.x+(e.clientX-rect.left-rect.width/2)/scale,y:view.y+(e.clientY-rect.top-rect.height/2)/scale}
}
world.onwheel=e=>{e.preventDefault();zoom(e.deltaY<0?1.5:1/1.5,coords(e))}
world.onpointerdown=e=>{
  if(!e.isPrimary)return
  world.setPointerCapture(e.pointerId)
  drag={...view,left:e.clientX,top:e.clientY}
}
world.onpointermove=e=>{
  if(!drag||!e.isPrimary)return
  const dx=e.clientX-drag.left,dy=e.clientY-drag.top
  if(Math.hypot(dx,dy)>4)drag.moved=true
  if(!drag.moved)return
  const scale=world.clientWidth*view.zoom/360
  view.x=drag.x-dx/scale
  view.y=drag.y-dy/scale
  repaint()
}
world.onpointerup=e=>{
  if(!drag||!e.isPrimary)return
  const {x,y}=coords(e)
  if(!drag.moved)selectPin(x,y)
  drag=null
}
world.onpointercancel=()=>{drag=null}
const normalized=s=>s.toLowerCase().normalize('NFD').replace(/\p{M}/gu,'')
el('search').oninput=e=>{
  const text=normalized(e.target.value.trim())
  const box=el('matches')
  box.replaceChildren()
  if(!text)return
  const pair=text.split(/[,\s]+/)
  if(pair.length===2&&pair[1]&&Math.abs(+pair[0])<=90&&Math.abs(+pair[1])<=180){
    selectPin(+pair[1],-pair[0],true)
    return
  }
  for(const [name,country,x,y] of places.filter(c=>normalized(c[0]).startsWith(text)).slice(0,5)){
    const btn=document.createElement('button')
    btn.textContent=name+', '+country
    btn.onclick=()=>{selectPin(x,-y,true);el('search').value=name}
    box.append(btn)
  }
  if(!box.children.length)box.textContent='No city found. Try coordinates.'
}
el('search').onkeydown=e=>{if(e.key==='Enter')el('matches').firstElementChild?.click()}
window.addEventListener('DOMContentLoaded',()=>{
new ResizeObserver(()=>{refreshLocation();repaint()}).observe(el('mini'))
new ResizeObserver(repaint).observe(world)
fetch('/world.json').then(r=>r.json()).then(([data,cities])=>{
  countries=data.map(([name,lon,lat,rank,path])=>({name,lon,lat,rank,path:new Path2D(path)}))
  places=cities
  refreshLocation()
  repaint()
}).catch(()=>{el('search').placeholder='Map unavailable. Enter coordinates below.'})
})
