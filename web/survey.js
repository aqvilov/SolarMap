const defaults={Width:1.134,Length:2.278,Gap:.02,Margin:.3}
let satellite, overlay, modules, vertices=[], dimensions, requestId=0, center, offset
// Keep points in the same wrapped map copy near the date line.
const asPair=p=>[p.Lat,p.Lon+360*Math.round((center[1]-p.Lon)/360)]
const asVertex=p=>({Lat:p.lat,Lon:p.wrap().lng})

function createSatellite(){
  satellite=L.map('imagery',{maxZoom:22,minZoom:3,doubleClickZoom:false,preferCanvas:true})
  satellite.attributionControl.setPrefix('<a href="https://leafletjs.com">Leaflet</a>')
  L.control.scale({imperial:false}).addTo(satellite)
  const tiles=L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',{
    maxNativeZoom:19,maxZoom:22,
    attribution:'<a href="https://services.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer">Esri</a>, Vantor, Earthstar Geographics, GIS User Community'
  })
  tiles.on('loading',()=>{$('tileStatus').textContent=''})
  tiles.on('tileerror',()=>{$('tileStatus').textContent='Some tiles are unavailable. Check your connection or zoom out.'})
  tiles.addTo(satellite)
  satellite.on('moveend',()=>{
    const pos=satellite.getCenter()
    $('satCoords').textContent=pos.lat.toFixed(5)+', '+pos.wrap().lng.toFixed(5)
  })
  modules=L.layerGroup().addTo(satellite)
  overlay=L.layerGroup().addTo(satellite)
  satellite.on('click',e=>{
    if(vertices.length>=64)return
    vertices.push(asVertex(e.latlng))
    redraw()
  })
  new ResizeObserver(()=>satellite.invalidateSize()).observe($('imagery'))
}
function openSurvey(fromMap){
  if(fromMap&&!$('choose').reportValidity())return
  const p=currentPin()
  center=fromMap?[+$('lat').value,+$('lon').value]:[-p.y,p.x]
  if(Math.abs(center[0])>85.05113){alert('Satellite map coverage ends at 85.05° latitude.');return}
  offset=fromMap?+$('utc').value*60:point?.Offset??120
  const reuse=footprint&&center[0]===-p.y&&center[1]===p.x
  vertices=reuse?structuredClone(footprint.Vertices):[]
  for(const key in defaults)$(key).value=reuse?footprint[key]:defaults[key]
  $('survey').showModal()
  if(!satellite)createSatellite()
  satellite.invalidateSize()
  recenter()
  redraw()
}
function recenter(){
  if(vertices.length>=2)satellite.fitBounds(vertices.map(asPair),{padding:[35,35],maxZoom:22,animate:false})
  else satellite.setView(center,18,{animate:false})
}

function redraw(){
  overlay.clearLayers()
  $('undo').disabled=$('clearShape').disabled=!vertices.length
  const line=vertices.length<3?L.polyline:L.polygon
  const shape=line(vertices.map(asPair),{color:'#ffbe41',weight:3,interactive:false,fillOpacity:.13}).addTo(overlay)
  vertices.forEach((v,i)=>{
    const marker=L.marker(asPair(v),{draggable:true,icon:L.divIcon({iconSize:[14,14]}),title:'Corner '+(i+1)}).addTo(overlay)
    marker.on('dragstart',()=>{requestId++;modules.clearLayers();$('useShape').disabled=true})
    marker.on('drag',()=>{
      vertices[i]=asVertex(marker.getLatLng())
      shape.setLatLngs(vertices.map(asPair))
    })
    marker.on('dragend',measure)
  })
  measure()
}

function drawRows(result){
  const width=result.Rotated?dimensions.Length:dimensions.Width
  for(const row of result.Rows||[]){
    const [a,b,c,d]=row.Corners
    const style={weight:1,color:'#b7f4ff',fillColor:'#09567d',fillOpacity:.78,interactive:false}
    if(result.Count>800){
      L.polygon(row.Corners.map(asPair),style).addTo(modules)
      continue
    }
    const step=width+dimensions.Gap
    const total=row.Count*step-dimensions.Gap
    const mix=(p,q,t)=>[p.Lat+(q.Lat-p.Lat)*t/total,asPair(p)[1]+(q.Lon-p.Lon)*t/total]
    for(let i=0;i<row.Count;i++){
      const left=i*step,right=left+width
      L.polygon([mix(a,b,left),mix(a,b,right),mix(d,c,right),mix(d,c,left)],style).addTo(modules)
    }
  }
}

async function measure(){
  const id=++requestId
  modules.clearLayers()
  $('useShape').disabled=true
  const report=$('capacity')
  report.textContent='Place at least three corners · '+vertices.length+' / 64'
  if(vertices.length<3)return
  if(!$('panelSize').checkValidity()){report.textContent='Check panel sizes and clearances.';return}
  dimensions={Vertices:vertices}
  for(const key in defaults)dimensions[key]=+$(key).value
  report.textContent='Fitting panels…'
  try{
    const response=await fetch('/api/v1/layout',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(dimensions)})
    if(!response.ok)throw Error(await response.text())
    const result=await response.json()
    if(id!==requestId)return
    drawRows(result)
    report.replaceChildren()
    element(report,'div',result.Area.toFixed(2)+' m² · '+vertices.length+' corners')
    element(report,'b',result.Count+' panels · '+result.KWp.toFixed(2)+' kWp')
    element(report,'div','Area-only limit: '+result.UpperBound+' panels')
    if(result.Count>800)element(report,'div','Large site shown as rows')
    $('useShape').disabled=!result.Count
  }catch(e){if(id===requestId)report.textContent=e.message}
}
$('satFromMap').onclick=()=>openSurvey(true)
$('satellite').onclick=()=>openSurvey(false)
$('exitSurvey').onclick=()=>$('survey').close()
$('focusSite').onclick=recenter
$('undo').onclick=()=>{vertices.pop();redraw()}
$('clearShape').onclick=()=>{vertices=[];redraw()}
$('panelSize').oninput=measure
$('panelSize').onsubmit=e=>e.preventDefault()
$('useShape').onclick=()=>{
  const mid=L.latLngBounds(vertices.map(asPair)).getCenter().wrap()
  if(Math.abs(mid.lng-center[1])>7.5)offset=Math.round(mid.lng/15)*60
  if(JSON.stringify(footprint?.Vertices)!==JSON.stringify(vertices))blocks=[]
  if(JSON.stringify(footprint)!==JSON.stringify(dimensions))mount={}
  footprint=structuredClone(dimensions)
  point={Lat:mid.lat,Lon:mid.lng,Offset:offset,Historical:!!point?.Historical && Math.abs(mid.lat-point.Lat)<.02 && Math.abs(mid.lng-point.Lon)<.02}
  $('survey').close()
  $('atlas').close()
  update()
}
$('detach').onclick=()=>{footprint=null;mount={};blocks=[];update()}
