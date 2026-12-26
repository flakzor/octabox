let ubuntuConfigured=false;
function configureUbuntuUI(){
 if(ubuntuConfigured)return;ubuntuConfigured=true;
 document.title='sbx-panel';document.querySelector('#loginForm h1').textContent='sbx-panel';document.querySelector('.brand strong').textContent='sbx-panel';
 $('addTun').classList.add('hidden');$('opkgWarning').classList.add('hidden');
 const update=document.querySelector('.update-card');update.querySelector('.update-title').textContent='Обновление панели из DEB';
 update.querySelector('p.hint').textContent='Выберите пакет sbx-panel для Ubuntu amd64. Настройки и профили сохраняются. При установке панель и ядро остановятся, соединения прервутся.';
 $('downgradeOption').classList.add('hidden');$('allowDowngrade').checked=false;
 $('updateFile').accept='.deb';$('updateFile').setAttribute('aria-label','Выбрать DEB');document.querySelector('label[for="updateFile"]').textContent='Выбрать DEB';
 update.querySelectorAll('p.hint')[update.querySelectorAll('p.hint').length-1].textContent='Если панель не вернулась, проверьте по SSH /var/lib/sbx-panel-update/install.log и systemctl status sbx-panel. Сохраните резервную копию перед обновлением.';
 document.querySelector('#uninstallForm').closest('details').classList.add('hidden');$('uninstallTile').classList.add('hidden');
 $('certStore').querySelector('option[value=system]').textContent='system — системное (Ubuntu)';$('certPath').placeholder='/etc/ssl/certs/ca-certificates.crt';
}
