const fields = [
  ['Label','Device'],['Count','Qty',1,500],['Watts','Watts',1,20000],
  ['Start','Start',0,23],['Hours','Hours',1,24]
]
function readRows() {
  return Array.from($('rows').children, row =>
    Object.fromEntries(fields.map(([key],i) => {
      const field = row.querySelectorAll('input')[i]
      return [key, i ? field.valueAsNumber : field.value.trim()]
    })))
}
function daily(devices) {
  return devices.reduce((sum,d)=>sum+d.Count*d.Watts*d.Hours,0)/1000
}
function refreshRows() {
  const values = readRows()
  const load = daily(values)
  $('amount').textContent = (Number.isFinite(load)?load:'—')+' kWh per day · allowed range 1–60'
  $('apply').disabled = !(load>=1 && load<=60)
  $('add').disabled = values.length>=10
}
function addRow(d) {
  const row = document.createElement('div')
  for (const [key,label,min,max] of fields) {
    const cell = document.createElement('label')
    cell.textContent = label
    const input = document.createElement('input')
    if (key !== 'Label') Object.assign(input,{type:'number',min,max})
    else input.maxLength=35
    input.required = true
    input.value = d[key]
    cell.append(input)
    row.append(cell)
  }
  const remove = document.createElement('button')
  remove.type='button'
  remove.textContent='×'
  remove.setAttribute('aria-label','Remove device')
  remove.onclick=()=>{row.remove();refreshRows()}
  row.append(remove)
  $('rows').append(row)
  refreshRows()
}
$('devices').onclick=()=>{
  $('rows').replaceChildren()
  const defaults = {
    school:[['Lights',40,10,7,8],['Computers',30,60,8,6],['Router',1,15,0,24]],
    home:[['Lights',6,10,18,6],['Fridge',1,150,0,8]],
    farm:[['Pump',1,2000,9,5],['Cooling',1,400,0,24]]
  }
  if(devices.length) devices.forEach(addRow)
  else defaults[$('profile').value].forEach(([Label,Count,Watts,Start,Hours])=>addRow({Label,Count,Watts,Start,Hours}))
  $('loads').showModal()
}
$('add').onclick=()=>addRow({Label:'',Count:1,Watts:100,Start:8,Hours:1})
$('rows').oninput=refreshRows
$('dismiss').onclick=()=>$('loads').close()
$('defaultLoad').onclick=()=>{$('loads').close();$('profile').oninput()}
$('schedule').onsubmit=e=>{
  e.preventDefault()
  devices=readRows()
  $('load').value=daily(devices)
  $('loads').close()
  update()
}
$('csv').onclick=async()=>{
  try {
    const res=await fetch('/api/v1/hourly.csv',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({Params:params(),Selected:selected})})
    if(!res.ok) throw Error()
    const link=document.createElement('a')
    link.href=URL.createObjectURL(await res.blob())
    link.download='solarmap-2023.csv'
    link.click()
    setTimeout(()=>URL.revokeObjectURL(link.href),10000)
  }catch{notice('Could not export hourly data. Please retry.')}
}
