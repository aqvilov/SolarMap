;(() => {
  const dialog = $('financeDialog')
  const fields = [
    ['BaseCost','Install + inverter $',0,100000], ['PanelCost','Per panel $',0,10000],
    ['StorageCost','Storage $/kWh',0,10000], ['MaintenancePct','O&M % of cost',0,100],
    ['Tariff','Avoided $/kWh',0,100], ['TariffGrowth','Tariff growth %',-20,30],
    ['Discount','Discount rate %',0,50], ['CostGrowth','Cost growth %',-20,30],
    ['PanelFade','PV loss %/yr',0,100],
    ['BatteryFade','Battery loss %/yr',0,100], ['BatteryLife','Battery life (yr)',1,25],
    ['BatteryPerKWh','New battery $/kWh',0,10000], ['InverterLife','Inverter life (yr)',1,25],
    ['InverterCost','New inverter $',0,100000]
  ]
  for (const [id,label,min,max] of fields) {
    const input = element(element($('rates'),'label',label),'input','')
    Object.assign(input,{type:'number',id,min,max,step:id.endsWith('Life')?1:'any',required:true})
  }
  let report, index, request, delay
  const money = n => n.toLocaleString('en-US',{style:'currency',currency:'USD',maximumFractionDigits:0})
  const years = n => n == null ? 'Over 25 yr' : n.toFixed(2)+' yr'
  const price = n => n == null ? '—' : '$'+n.toFixed(3)
  const columns = [
    ['Year','Year'],['PanelPct','PV %'],['UsableKWh','Usable battery kWh'],
    ['Generated','Generated kWh'],['Delivered','Used kWh'],['Tariff','USD/kWh'],
    ['Savings','Savings $'],['Maintenance','O&M $'],['BatteryCost','Battery $'],
    ['InverterCost','Inverter $'],['Net','Net $'],['Discounted','Discounted $'],
    ['Balance','Balance $'],['PresentBalance','Present balance $']
  ]

  function chart(rows) {
    const values = rows.flatMap(r => [r.Balance,r.PresentBalance])
    const low = Math.min(...values), high = Math.max(0,...values)
    const x = i => 82+19*i
    const y = v => 16+130*(high-v)/(high-low)
    let svg = '<svg viewBox="0 0 572 180" role="img" aria-label="Cumulative cash flow in USD by year" fill="#546b60" font-size="12">'
    for (const v of new Set([high,0,low])) {
      if (v && Math.abs(y(v)-y(0))<14) continue
      svg += `<path d="M80 ${y(v)}H560" stroke="${v?'#e1e9e3':'#97a79d'}"/><text x="74" y="${y(v)+4}" text-anchor="end">${v.toLocaleString('en-US',{notation:'compact'})}</text>`
    }
    for (let i=0;i<=25;i+=5) svg += `<text x="${x(i)}" y="168" text-anchor="middle">${i}</text>`
    for (const [key,color,dash] of [['Balance','#157357','none'],['PresentBalance','#ad6016','6 3']]) {
      const points = rows.map(r => x(r.Year)+','+y(r[key])).join(' ')
      svg += `<polyline fill="none" stroke="${color}" stroke-width="2.6" stroke-dasharray="${dash}" points="${points}"/>`
    }
    $('cashChart').innerHTML = svg+'</svg>'
  }

  function show() {
    $('financeOptions').replaceChildren()
    report.Systems.forEach((s,i) => {
      const btn = element($('financeOptions'),'button',names[i])
      element(btn,'b','NPV '+money(s.NPV))
      btn.setAttribute('aria-pressed',i===index)
      btn.onclick = () => { index=i; show() }
    })
    const s = report.Systems[index]
    $('financeSite').textContent = locationLabel(params())+' · '+s.Panels+' panels · '+s.Battery+' kWh battery · '+money(s.Cost)+' upfront'+(s.Cost>params().Budget?' · Over project budget':'')
    $('metrics').replaceChildren()
    for (const [label,value] of [
      ['Payback',years(s.Payback)],['Discounted payback',years(s.DiscountedPayback)],
      ['25-year ROI',s.ROI.toFixed(1)+'%'],['Net present value',money(s.NPV)],
      ['LCOE / kWh',price(s.LCOE)],['Cost / used kWh',price(s.DeliveredCost)]
    ]) element(element($('metrics'),'div',label),'b',value)
    chart(s.Years)
    const end = s.Years[25]
    $('wear').textContent = 'Year 25 · '+end.PanelPct.toFixed(1)+'% PV output retained · '+fmt(end.Generated)+' kWh generated · '+end.UsableKWh.toFixed(2)+' kWh usable storage'
    $('flows').replaceChildren()
    const header = $('flows').createTHead().insertRow()
    for (const [,title] of columns) element(header,'th',title)
    const body = $('flows').createTBody()
    for (const row of s.Years) {
      const tr = body.insertRow()
      for (const [key] of columns) tr.insertCell().textContent = row[key].toLocaleString('en-US',{maximumFractionDigits:key==='Tariff'?5:2})
    }
  }

  $('cashCSV').onclick = () => {
    const csv = [columns.map(c=>c[1]),...report.Systems[index].Years.map(row=>columns.map(([key])=>row[key]))]
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([csv.map(r=>r.join(',')).join('\r\n')],{type:'text/csv'}))
    link.download = 'solarmap-'+names[index]+'-25y.csv'
    link.click()
    setTimeout(()=>URL.revokeObjectURL(link.href),1000)
  }

  function calculate(settings, initialize=false) {
    clearTimeout(delay)
    request?.abort()
    const {signal} = request = new AbortController()
    $('applyFinance').disabled = true
    $('projection').inert = true
    if (initialize) $('projection').hidden = true
    $('rates').inert = initialize
    $('financeStatus').textContent = settings===false ? 'Check the highlighted values.' : 'Simulating 25 years…'
    if (settings===false) return
    if (settings && settings.BaseCost + settings.PanelCost < 1) {
      $('financeStatus').textContent = 'Installation plus one panel must cost at least $1.'
      return
    }
    delay = setTimeout(async()=>{
      try {
        const res = await fetch('/api/v1/finance',{method:'POST',signal,headers:{'Content-Type':'application/json'},
          body:JSON.stringify({...params(),Finance:settings})})
        if (!res.ok) throw Error()
        const data = await res.json()
        if (signal.aborted) return
        report = data
        if (initialize) for (const [id] of fields) $(id).value = data.Assumptions[id]
        show()
        $('financeStatus').textContent = ''
        $('projection').inert = false
        $('applyFinance').disabled = $('projection').hidden = false
      } catch {
        if (!signal.aborted) $('financeStatus').textContent = 'Calculation failed. Check settings and retry.'
      } finally {
        if (!signal.aborted) $('rates').inert = false
      }
    },initialize?0:250)
  }
  $('assumptions').onsubmit = e => e.preventDefault()
  $('assumptions').oninput = () => calculate($('assumptions').checkValidity() && Object.fromEntries(fields.map(([id])=>[id,+$(id).value])))
  $('defaultRates').onclick = () => calculate(null,true)
  $('openFinance').onclick = () => {
    index = selected
    $('ledger').open = false
    $('financeSite').textContent = locationLabel(params())
    calculate(finance,true)
    dialog.showModal()
    dialog.scrollTop = 0
  }
  $('closeFinance').onclick = () => dialog.close()
  dialog.onclose = () => { clearTimeout(delay); request?.abort() }
  $('applyFinance').onclick = () => {
    finance = report.Assumptions
    save()
    dialog.close()
  }
})()
