const $=id=>document.getElementById(id)
const ids=['city','profile','load','budget','date','storm','period']
const cities=[[-25.75,28.19],[-33.925,18.42],[-29.86,31.02],[-26.2,28.04],[-28.46,21.24]]
const names=['Economy','Balanced','Resilient']
const usd=x=>'$'+x.toLocaleString('en-US')
const fmt=x=>Math.round(x).toLocaleString('en-US')
let finance=null, mount={}, blocks=[], footprint=null, point=null, selected=1, results, generation=0, devices=[]
const key='solarmap-v1'
try{
 const state=JSON.parse(localStorage.getItem(key))
 if(state){
 for(const id of ids) $(id)[id==='storm'?'checked':'value']=state[id]
 selected=state.selected
 devices=state.devices||[]
 point=state.point||null
 finance=state.finance||null
 mount=state.mount||{}
 blocks=state.blocks||[]
 footprint=state.footprint||null
 }
}catch{}
function save(){
 const data={selected,devices,point,footprint,blocks,mount,finance}
 for(const id of ids)data[id]=$(id)[id==='storm'?'checked':'value']
 try{localStorage.setItem(key,JSON.stringify(data))}catch{}
}
let timer, controller
function update(){
 const token=++generation
 $("load").readOnly=devices.length>0; $("devices").textContent=devices.length?devices.length+" appliances · Edit":"Configure appliances"; $("csv").disabled=true
 clearTimeout(timer)
 controller?.abort();controller=new AbortController();$("savePlan").disabled=true
 $('money').textContent=usd(+$('budget').value)
 refreshLocation()
 $('detach').hidden=!footprint
 $('siteSummary').textContent=footprint?'Checking layout…':''
 $('print').disabled=true
 $('results').inert=true
 $('results').style.opacity='.45'
 if(!$('load').checkValidity()||!$('date').checkValidity()){
 $('status').textContent='Enter 1–60 kWh and a date in 2023'
 return
 }
 $('status').textContent='Calculating…'
 timer=setTimeout(async()=>{
 try{
 const body=params()
 const response=await fetch('/api/plan',{signal:controller.signal,method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})
 if(!response.ok)throw Error(response.status===502?'ERA5 unavailable. Choose Offline estimate or retry.':'Check your project settings.')
 const data=await response.json()
 if(token!==generation)return
 if(footprint)$('siteSummary').textContent=response.headers.get('X-Site-Layout')||'Outline attached'
 results=data
 render()
 $('status').textContent=(point&&!point.Historical?'Solar estimate':'ERA5 · 2023')+(body.Storm?' · Cloud stress test':'')
 $('results').inert=false
 $('results').style.opacity='1'
 $('print').disabled=false
 $("savePlan").disabled=false
 $("csv").disabled=false
 }catch(e){if(token===generation){$('status').textContent=e.message;$('results').style.opacity='0';}}
 },130)
}
function render(){
 const r=results[selected]
 $('summary').innerHTML='<small>'+ locationLabel(params())+' · '+names[selected]+'</small>Annual demand covered<b>'+r.Coverage.toFixed(2)+'%</b>'+fmt(r.Generated)+' kWh generated per year'
 $('cards').innerHTML=results.map((s,i)=>`<button aria-pressed="${selected===i}" class="${selected===i?'chosen':''}"><b>${names[i]} <em>${s.Coverage.toFixed(1)}%</em></b><span>${usd(s.Cost)}</span>${s.Panels} panels · ${+(s.Panels*.55).toFixed(2)} kWp<br>${s.Battery} kWh battery<br>${60+i*20}% budget cap</button>`).join('')
 document.querySelectorAll('#cards button').forEach((btn,i)=>btn.onclick=()=>{selected=i;render()})
 $('stats').innerHTML='<div>Unmet demand<b>'+fmt(r.Shortfall)+' kWh</b></div><div>Hours with deficit<b>'+r.Hours+' h</b></div><div>Unused solar<b>'+fmt(r.Surplus)+' kWh</b></div>'
 const details=[]
 if(mount.Tilt)details.push(mountLabel(mount))
 if(blocks.length)details.push(blocks.length+(blocks.length===1?' obstacle':' obstacles'))
 if(details.length)details.push(r.ShadeLoss.toFixed(1)+' kWh/year lost to shade')
 $('flatReset').hidden=!mount.Tilt
 $('annualShade').textContent=details.join(' · ')
 chart(r);save()
}
function chart(r){
 const monthly=$('period').selectedIndex
 const points=monthly?r.Monthly:r.Daily
 const labels=monthly?'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' '):points.map((_,i)=>String(i).padStart(2,'0')+':00')
 const max=Math.ceil(Math.max(...points.flatMap(p=>[p.Solar,p.Demand]))*2)/2
 const dx=648/points.length
 let html='<svg viewBox="0 0 700 180" font-size="12" fill="#63796f">'
 for(let i=0;i<=4;i++){
 const y=150-i*35
 html+=`<path stroke="#e2e8e4" d="M44 ${y}H692"/><text x="0" y="${y+4}">${+(max*i/4).toFixed(2)}</text>`
 }
 points.forEach((p,i)=>{
 const x=44+i*dx
 for(const [j,v] of [p.Solar,p.Demand,p.Missing].entries()){
 const h=v*140/max
 html+=`<rect x="${x+dx*(.11+j*.27)}" y="${150-h}" width="${dx*.24}" height="${h}" rx="1.5" fill="${['#ffb337','#13816b','#da6452'][j]}"/>`
 }
 if(monthly||i%3===0)html+=`<text x="${x+dx/2}" text-anchor="middle" y="172">${labels[i]}</text>`
 html+=`<rect data-i="${i}" x="${x}" y="0" width="${dx}" height="155" fill="transparent"/>`
 })
 $('chart').innerHTML=html+'</svg>'
 function show(i){
 const p=points[i]
 $('readout').textContent=labels[i]+' · Solar '+p.Solar.toFixed(2)+' · Demand '+p.Demand.toFixed(2)+' · Unmet '+p.Missing.toFixed(2)+(monthly?'':' · Battery '+p.Charge.toFixed(2))+' kWh'
 }
 show(monthly?0:12)
 $('chart').onpointermove=e=>{if(e.target.dataset.i)show(+e.target.dataset.i)}
}
for(const id of ids)$(id).oninput=()=>{
 if(id==="city"){point=null;footprint=null;blocks=[];mount={}}
 if(id==="profile") devices=[];if(id==="profile")$('load').value={school:22,home:9,farm:35}[$(id).value]
 update()
}
$('flatReset').onclick=()=>{mount={};update()}
$('print').onclick=()=>window.print()
$('reset').onclick=()=>{localStorage.removeItem(key);location.reload()}
update()

function params(){
 return {Finance:finance,Mount:mount,Blocks:blocks,Footprint:footprint,Devices:devices,Location:point,City:point?0:$('city').selectedIndex,Profile:$('profile').value,Load:+$('load').value,
 Budget:+$('budget').value,Storm:$('storm').checked,
 Day:1+($('date').valueAsNumber-Date.UTC(2023,0,1))/86400000}
}

function mountLabel(m){
 return Number(m.Tilt.toFixed(2))+'° tilt · '+Number(m.Azimuth.toFixed(2))+'° azimuth · +'+(m.RowGap||0)+' m between rows'
}
