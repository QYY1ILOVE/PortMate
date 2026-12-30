using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Text;
using System.Web.Script.Serialization;
using System.Windows.Forms;

class GamePort{
    public string Key,Name,Proto,Address,Hint;
    public int Port,PID;
    public bool New,Allowed;
}
class Reply{
    public string mode,info,until,entry,error;
    public int count,failed;
    public string log,protocol;
    public ulong sent,received;
    public bool testing;
    public GamePort[] rows;
    public string[] ips,bindings;
}
class Engine : IDisposable {
    Process core;
    string path;
    public int Id {get{return core.Id;}}
    JavaScriptSerializer json=new JavaScriptSerializer();
    public Engine(){
        var name="PortMate-"+Guid.NewGuid().ToString("N")+".exe";
        try{
            FileStream file;
            path=Path.Combine(Path.GetTempPath(),name);
            try{file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);}
            catch(UnauthorizedAccessException){
                path=Path.Combine(Application.StartupPath,name);
                file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);
            }
            using(var output=file)
            using(var input=typeof(Engine).Assembly.GetManifestResourceStream("core"))
                input.CopyTo(output);
            core=Process.Start(new ProcessStartInfo(path,"--desktop"){
                UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,
                RedirectStandardOutput=true,StandardOutputEncoding=Encoding.UTF8
            });
        }catch{Dispose();throw;}
    }
    public Reply Call(string op,GamePort game=null,string ip=null,string invitation=null,int port=0){
        var body=json.Serialize(new{Op=op,Key=game==null?"":game.Key,IP=ip,Invite=invitation,Port=port});
        var bytes=Encoding.UTF8.GetBytes(body+"\n");
        var stream=core.StandardInput.BaseStream;
        stream.Write(bytes,0,bytes.Length);stream.Flush();
        var line=core.StandardOutput.ReadLine();
        if(line==null)throw new IOException("联机服务已停止，请重新打开程序。");
        var d=json.Deserialize<Reply>(line);
        if(d.error!=null)throw new Exception(d.error);
        return d;
    }
    public Process AllowRoom(int port){
        if(port<1024 || port>65535 || core.HasExited)throw new Exception("请检查房间端口");
        string script;
        using(var reader=new StreamReader(typeof(Engine).Assembly.GetManifestResourceStream("firewall")))
            script="$engineId="+core.Id+"; $port="+port+"; "+reader.ReadToEnd();
        string ps=Path.Combine(Environment.SystemDirectory,@"WindowsPowerShell\v1.0\powershell.exe");
        return Process.Start(new ProcessStartInfo(ps,"-NoProfile -NonInteractive -Command \""+script+"\""){
            Verb="runas",UseShellExecute=true,WindowStyle=ProcessWindowStyle.Hidden
        });
    }
    public void Dispose(){
        if(core!=null){
            try{core.StandardInput.Close();if(!core.WaitForExit(1600))core.Kill();}catch{}
            core.Dispose();
        }
        try{File.Delete(path);}catch(IOException){}catch(UnauthorizedAccessException){}
    }
}
class PortMate:Form{
    readonly Engine core;
    readonly Timer pulse=new Timer{Interval=3000};
    readonly Panel page=new Panel{Bounds=new Rectangle(32,84,840,510)};
    readonly Color bg=Art.Hex("F4F7FC");
    Label network,stats,notice;
    TextBox logBox;
    ActionButton testButton;
    string previousLog="";
    Process guard;
    int guardPort;
    string[] ips=new string[0];
    GamePort selected;
    bool live,waiting;
    Action refresh;
    int ticks;
    static Font F(int size,bool bold=false){
        return new Font("Microsoft YaHei UI",size,bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Pixel);
    }
    Label L(Control p,string text,int x,int y,int w,int h,int size=15,string color="182744",bool bold=false){
        var label=new Label{Text=text,Font=F(size,bold),AutoEllipsis=true,BackColor=Color.Transparent,ForeColor=Art.Hex(color),
            TextAlign=ContentAlignment.MiddleLeft,UseMnemonic=false,Bounds=new Rectangle(x,y,w,h)};
        p.Controls.Add(label);return label;
    }
    void Safe(Action fn){
        try{fn();}catch(Exception ex){MessageBox.Show(this,ex.Message,"PortMate · 操作提示",MessageBoxButtons.OK,MessageBoxIcon.Information);}
    }
    ActionButton B(Control p,string text,int x,int y,int w,Action click,bool primary=false,int h=44){
        var b=new ActionButton{Text=text,Font=F(15,true),Bounds=new Rectangle(x,y,w,h),Primary=primary};
        b.Click+=(s,e)=>Safe(click);p.Controls.Add(b);return b;
    }
    Surface Card(int x,int y,int w,int h){
        var s=new Surface{Bounds=new Rectangle(x,y,w,h)};page.Controls.Add(s);return s;
    }
    void Clear(){
        waiting=false;refresh=null;stats=null;
        while(page.Controls.Count>0)page.Controls[0].Dispose();
    }
    void Heading(string title,string sub){
        Clear();
        L(page,title,0,0,695,40,26,"182744",true);
        L(page,sub,0,43,745,26,14,"5C6C86");
        B(page,"返回首页",724,3,116,Home);
    }
    PortMate(Engine engine){
        core=engine;
        Text="PortMate   ·   游戏联机助手";
        StartPosition=FormStartPosition.CenterScreen;
        BackColor=bg;ClientSize=new Size(904,637);MaximizeBox=false;
        FormBorderStyle=FormBorderStyle.FixedSingle;AutoScaleMode=AutoScaleMode.None;
        Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        var logo=new PictureBox{Image=Icon.ToBitmap(),SizeMode=PictureBoxSizeMode.Zoom,Bounds=new Rectangle(33,23,36,36)};
        Controls.Add(logo);Controls.Add(page);
        L(this,"PortMate",78,16,142,46,25,"182744",true);
        network=L(this,"正在检查网络",310,22,441,36,14,"416182");
        network.TextAlign=ContentAlignment.MiddleRight;
        B(this,"使用帮助",766,20,106,HelpPage,false,40);
        L(this,"PortMate   /   0.3  Alpha      ·      Windows",32,595,355,28,12,"687895");
        var footer=L(this,"不使用中继    ·    按需临时放行",477,595,395,28,12,"687895");
        footer.TextAlign=ContentAlignment.MiddleRight;
        FormClosing+=(s,e)=>{if(live && !ConfirmStop())e.Cancel=true;};
        pulse.Tick+=(s,e)=>{
            try{
                var d=core.Call("status");
                if(live){
                    if(d.mode==null){previousLog=d.log;live=false;Home();notice.Text="会话已结束，可在使用帮助中查看上次日志。";}
                    else UpdateStats(d);
                }else if(waiting && refresh!=null)refresh();
                else if(++ticks%5==0)Network(core.Call("scan"));
            }catch(Exception ex){pulse.Stop();MessageBox.Show("与联机核心通信失败。请重新启动。\n"+ex.Message);}
        };
        Home();pulse.Start();
    }
    void Network(Reply d){
        ips=d.ips??new string[0];
        network.Text=ips.Length>0?"●   已检测到 IPv6   ·   入站待验证":"●   未检测到公网 IPv6   ·   可检测端口";
        network.ForeColor=Art.Hex(ips.Length>0?"087961":"985514");
    }
    void Home(){
        pulse.Interval=3000;
        Clear();
        var hero=Card(0,0,840,160);hero.Banner=true;
        L(hero,"一起开一局",30,23,390,55,34,"FFFFFF",true);
        L(hero,"选好游戏，复制邀请，就能和好友联机。",32,84,460,32,16,"E2E9FF");
        var a=Card(0,180,410,225);
        var b=Card(430,180,410,225);
        L(a,"01    /    我是房主",24,16,345,30,14,"2358E9",true);
        L(a,"创建房间",24,53,360,39,24,"182744",true);
        L(a,"跟着提示开房，自动查找游戏端口。",24,98,371,30,15,"566781");
        B(a,"开始检测    →",24,153,362,()=>Detect(false),true,48);
        L(b,"02    /    我是玩家",24,16,345,30,14,"087961",true);
        L(b,"加入好友",24,53,360,39,24,"182744",true);
        L(b,"粘贴好友私发的邀请，获取游戏连接地址。",24,98,375,30,15,"566781");
        B(b,"粘贴邀请    →",24,153,362,Join,false,48);
        var tool=Card(0,425,840,76);
        notice=L(tool,"已经在游戏里开好房间？可以直接查看正在使用的端口。",22,14,630,46,14,"415374");
        B(tool,"查看全部端口",660,16,158,()=>Detect(true));
        Network(core.Call("scan"));
    }
    void Detect(bool all){
        var first=core.Call(all?"reset":"before");Network(first);
        Heading(all?"选择游戏端口":"现在去游戏里创建房间",all?"请核对游戏进程。泰拉瑞亚选 TCP，Mayday 局域网模式选 UDP 7777。":"已记录当前端口。开房后回到这里，每 3 秒自动检查一次新增端口。");
        var card=Card(0,86,840,346);
        var query=new TextBox{Bounds=new Rectangle(115,22,262,32),Font=F(16)};
        L(card,"搜索进程",20,16,92,36,14,"51627C");card.Controls.Add(query);
        B(card,"刷新",391,14,88,()=>refresh());
        B(card,all?"重新检测":"查看全部端口",491,14,155,()=>Detect(!all));
        var count=L(card,"",653,15,166,40,14,"637594");count.TextAlign=ContentAlignment.MiddleRight;
        var table=new ListView{Bounds=new Rectangle(18,72,804,248),View=View.Details,FullRowSelect=true,HideSelection=false,
            MultiSelect=false,BorderStyle=BorderStyle.None,Font=F(15),ForeColor=Art.Hex("243655"),HeaderStyle=ColumnHeaderStyle.Nonclickable};
        table.Columns.Add("游戏 / 进程",248);table.Columns.Add("端口",100);table.Columns.Add("协议",85);
        table.Columns.Add("进程 ID",102);table.Columns.Add("识别线索",224);
        card.Controls.Add(table);
        var empty=L(card,"",30,135,780,88,16,"5C6C86");empty.TextAlign=ContentAlignment.MiddleCenter;empty.BringToFront();
        var help=L(page,"选择一条属于游戏的记录。",2,445,598,49,14,"586985");
        var next=B(page,"确认游戏    →",644,447,196,Confirm,true,48);next.Enabled=false;
        Action selection=()=>{
            selected=table.SelectedItems.Count==0?null:(GamePort)table.SelectedItems[0].Tag;
            next.Enabled=selected!=null && selected.Allowed;
            help.Text=selected==null?"只选确定属于游戏的端口，避免共享其他服务。":
                selected.Allowed?selected.Name+"   ·   "+selected.Proto+" "+selected.Port+"   ·   "+selected.Address:
                selected.Hint!=""?selected.Hint:"此地址或端口不支持共享。";
        };
        table.SelectedIndexChanged+=(s,e)=>selection();
        GamePort[] rows=first.rows??new GamePort[0];
        Action render=()=>{
            string key=selected==null?null:selected.Key;
            table.BeginUpdate();table.Items.Clear();
            foreach(var p in rows){
                if(!all&&!p.New)continue;
                if((p.Name+" "+p.Port+" "+p.PID+" "+p.Hint+" "+p.Proto).IndexOf(query.Text.Trim(),StringComparison.OrdinalIgnoreCase)<0)continue;
                string tag=p.Hint!=""?p.Hint:p.New?"开房后新增":"请核对进程";
                var item=new ListViewItem(new[]{p.Name,p.Port.ToString(),p.Proto,p.PID.ToString(),tag}){Tag=p};
                if(!p.Allowed)item.ForeColor=Art.Hex("818CA2");
                else if(p.Hint!="")item.ForeColor=Art.Hex("086D59");
                table.Items.Add(item);
                if(key==p.Key)item.Selected=true;
            }
            table.EndUpdate();selection();table.Visible=table.Items.Count!=0;
            empty.Visible=table.Items.Count==0;
            empty.Text=query.Text!=""?"没有匹配结果，请调整搜索词。":all?"没有找到端口，请打开游戏后刷新。":"等待游戏开房…\n如果游戏已开房，试试「查看全部端口」。";
            count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        refresh=()=>{
            var d=core.Call("scan");Network(d);
            var found=d.rows??new GamePort[0];
            if(!rows.Select(p=>p.Key).SequenceEqual(found.Select(p=>p.Key))){rows=found;render();}
            else count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        query.TextChanged+=(s,e)=>render();render();waiting=!all;
    }
    void Confirm(){
        var game=selected;if(game==null)return;
        Network(core.Call("scan"));
        Heading("确认分享的游戏","只有点击「创建邀请」后，才会开始对外监听。");
        var c=Card(0,85,840,324);
        L(c,game.Name,25,20,777,42,22,"182744",true);
        L(c,game.Proto+"   /   "+game.Port+"       ·       进程 ID   "+game.PID,26,63,730,33,15,"596D8B");
        L(c,"房主 IPv6 地址",25,113,740,30,15,"243655",true);
        var box=new ComboBox{Bounds=new Rectangle(28,153,778,38),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(17)};
        c.Controls.Add(box);box.Items.AddRange(ips);if(ips.Length>0)box.SelectedIndex=0;
        L(c,ips.Length==0?"未找到全球单播 IPv6 地址。可尝试连接手机热点，再点击「检查网络」。":"请核对游戏进程。只向可信好友发送邀请，任何持有邀请的人都可以连接该服务。",25,202,785,59,15,"965515");
        L(c,"房主需允许 IPv6 入站。请保持防火墙开启。",25,267,780,34,14,"586985");
        B(page,"检查网络",0,445,145,()=>{selected=game;Confirm();});
        B(page,"创建邀请",630,445,210,()=>Session(core.Call("host",game,box.Text)),true,48).Enabled=ips.Length>0;
    }
    void Join(){
        Heading("加入好友","粘贴好友发来的完整邀请。请核对来源，邀请应以 PM2- 开头。");
        var c=Card(0,85,840,328);
        L(c,"房间邀请",24,20,300,40,17,"182744",true);
        var code=new TextBox{Multiline=true,MaxLength=512,Font=F(16),Bounds=new Rectangle(27,80,785,99)};
        c.Controls.Add(code);B(c,"从剪贴板粘贴",633,16,179,()=>code.Text=Clipboard.GetText().Trim());
        L(c,"游戏内连接端口",24,196,246,38,15,"182744",true);
        var port=new NumericUpDown{Minimum=0,Maximum=65535,Value=7777,Bounds=new Rectangle(28,240,168,36),Font=F(17)};
        c.Controls.Add(port);
        L(c,"默认 7777。填 0 自动选择空闲端口，仅适用于能改端口的游戏。",214,232,592,48,14,"596D8B");
        L(page,"本机地址",0,442,95,46,14,"586985");
        var bind=new ComboBox{DropDownStyle=ComboBoxStyle.DropDownList,Font=F(16),Bounds=new Rectangle(97,452,175,32)};
        bind.Items.AddRange(core.Call("scan").bindings);bind.SelectedIndex=0;page.Controls.Add(bind);
        L(page,"默认回环地址，游戏拒绝时再切换。",283,442,330,46,14,"586985");
        B(page,"启动并测试连接",618,444,222,()=>Session(core.Call("join",null,bind.Text,code.Text.Trim(),(int)port.Value)),true,48);
        code.Select();
    }
    void Session(Reply d,bool preview=false){
        Clear();live=true;bool host=d.mode=="host";pulse.Interval=800;
        guard=null;guardPort=0;
        L(page,host?"房间已创建":"加入好友  /  "+d.protocol,0,0,340,45,24,"182744",true);
        B(page,"结束会话",703,0,135,()=>{if(ConfirmStop()){
            previousLog=core.Call("stop").log;live=false;Home();
        }},false,41);
        var c=Card(0,57,840,142);
        L(c,host?"邀请仅私发给好友  ·  "+d.protocol:"在游戏中通过 IP 加入",18,8,460,33,15,"182744",true);
        var info=new TextBox{Text=d.info,ReadOnly=true,Multiline=true,Bounds=new Rectangle(21,50,588,65),Font=F(host?14:22),BackColor=Color.White};
        c.Controls.Add(info);
        ActionButton copy=null;
        copy=B(c,host?"复制邀请":"复制 IP 地址",624,15,195,()=>{
            Clipboard.SetText(host?d.info:d.info.Split(':')[0]);copy.Text="已复制";
        },true);
        if(host){
            guardPort=int.Parse(d.entry.Split(':').Last());
            B(c,"临时放行入站",624,76,195,()=>Allow(guardPort));
        }else{
            testButton=B(c,"重新测试",624,76,195,()=>UpdateStats(core.Call("probe")));
        }
        stats=L(page,"",0,202,839,39,14,"345779",true);
        var box=Card(0,245,840,260);
        L(box,"连接日志",16,6,113,41,17,"182744",true);
        L(box,"只记录阶段、耗时和流量，不含邀请或公网地址",128,7,453,41,13,"586985");
        logBox=new TextBox{ReadOnly=true,Multiline=true,WordWrap=true,ScrollBars=ScrollBars.Vertical,
            Bounds=new Rectangle(20,56,800,187),Font=F(14),BorderStyle=BorderStyle.None,BackColor=Color.White,ForeColor=Art.Hex("253D64")};
        box.Controls.Add(logBox);
        B(box,"复制日志",591,9,108,()=>CopyLog(logBox.Text),false,35);
        B(box,"保存日志",710,9,108,()=>SaveLog(logBox.Text),false,35);
        if(!host&&!preview)d=core.Call("probe");
        UpdateStats(d);
    }
    void Allow(int port){
        if(guard!=null&&!guard.HasExited){MessageBox.Show("本房间已提交临时规则申请，请查看日志。");return;}
        string description="仅为当前联机核心、本机所选 IPv6 地址和 TCP "+port+" 添加临时入站放行。\n\n仅适用于当前网络配置文件。关房后约 3 秒清理，最长 4 小时。需要在 Windows 管理员提示中确认。\n\n确定继续吗？";
        if(MessageBox.Show(this,description,"临时放行本房间",MessageBoxButtons.YesNo,MessageBoxIcon.Question)!=DialogResult.Yes)return;
        guard=core.AllowRoom(port);UpdateStats(core.Call("status"));
    }
    string GuardStatus(){
        if(guard==null)return "";
        string name="PortMate-Room-"+core.Id+"-"+guardPort;
        if(guard.HasExited)return guard.ExitCode==0?"临时放行守护已退出":"临时放行未完成，请检查系统权限";
        try{
            var t=Type.GetTypeFromProgID("HNetCfg.FwPolicy2");
            dynamic fw=Activator.CreateInstance(t);
            dynamic rule=fw.Rules.Item(name);
            if(rule.Enabled && rule.Action==1)return "本房间已添加临时放行";
        }catch{}
        return "正在核对临时规则";
    }
    void CopyLog(string text){
        if(String.IsNullOrWhiteSpace(text))return;
        Clipboard.SetText("PortMate v0.3 Alpha\r\n"+text);
        MessageBox.Show(this,"日志已复制。请把双方日志一起发来排查。","PortMate");
    }
    void SaveLog(string text){
        using(var dlg=new SaveFileDialog{FileName="PortMate-"+DateTime.Now.ToString("yyyyMMdd-HHmmss")+".txt",Filter="文本日志|*.txt"}){
            if(dlg.ShowDialog(this)==DialogResult.OK)File.WriteAllText(dlg.FileName,"PortMate v0.3 Alpha\r\n"+text,Encoding.UTF8);
        }
    }
    void UpdateStats(Reply d){
        if(d.mode=="join"){
            testButton.Enabled=!d.testing;testButton.Text=d.testing?"测试中…":"重新测试";
            network.Text="●   连通测试不计入游戏连接数";
        }else{
            network.Text=guard==null?"●   等待好友测试入站":GuardStatus();
            if(d.log.Contains("已回送")||d.count>0)network.Text="●   已接收认证连接   "+(guard==null?"":network.Text);
        }
        network.ForeColor=Art.Hex("345779");
        stats.Text=String.Format("{0} 条转发   ·   {1} 次失败   ·   发送 {2:N0} B   ·   接收 {3:N0} B   ·   {4} 到期",d.count,d.failed,d.sent,d.received,d.until);
        if(logBox.Text!=d.log){
            logBox.Text=d.log;logBox.SelectionStart=logBox.TextLength;logBox.ScrollToCaret();
        }
    }
    bool ConfirmStop(){
        return MessageBox.Show(this,"当前连接将断开，确定结束会话吗？","PortMate",MessageBoxButtons.YesNo,MessageBoxIcon.Question)==DialogResult.Yes;
    }
    void HelpPage(){
        if(!live&&!String.IsNullOrEmpty(previousLog)&&MessageBox.Show(this,"要保存上次会话的诊断日志吗？点「否」继续查看帮助。","PortMate",MessageBoxButtons.YesNo)==DialogResult.Yes){SaveLog(previousLog);return;}
        MessageBox.Show(this,"房主\n在游戏主菜单选择「开始检测」，再切回游戏开房。选中新增的游戏进程，确认端口，复制邀请私发给好友。\n\n玩家\n选择「加入好友」，粘贴邀请。测试通过后在游戏中填写界面显示的 IP 和端口。\n\n连不上？\n双方需要 IPv6 网络，房主需要能接收入站连接。试试交换房主或切换手机热点。请勿关闭防火墙。\n\n测试通过后再进游戏。支持单端口 TCP 或实验性 UDP，不转发局域网广播。房间最长 4 小时。", "PortMate  ·  使用帮助");
    }
    [STAThread]
    static void Main(string[] args){
        Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
        try{
            using(var engine=new Engine())
            using(var form=new PortMate(engine)){
                if(args.Length==1 && args[0]=="--preview"){
                    form.ShowInTaskbar=false;form.StartPosition=FormStartPosition.Manual;
                    form.Location=new Point(-15000,-15000);form.Show();
                    var fixture=new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback,0);
                    for(int i=0;i<7;i++){
                        if(i==1)form.Detect(false);
                        if(i==2)form.Join();
                        if(i==3){
                            form.Detect(false);fixture.Start();form.refresh();
                            int port=((System.Net.IPEndPoint)fixture.LocalEndpoint).Port;
                            var table=form.page.Controls.OfType<Surface>().Single().Controls.OfType<ListView>().Single();
                            var item=table.Items.Cast<ListViewItem>().Single(v=>((GamePort)v.Tag).Port==port&&((GamePort)v.Tag).Proto=="TCP");
                            item.Selected=true;
                            if(form.selected==null||!form.selected.Allowed)throw new Exception("Selection failed");
                        }
                        if(i==4)form.Confirm();
                        if(i==5)form.Session(new Reply{mode="join",info="127.0.0.1:7777",protocol="TCP",until="23:45",log="19:30:01.036  #1 +0ms  连通测试 · 正在连接房主 IPv6 TCP\r\n19:30:01.037  #1 +1ms  TCP 已连接 · 开始 TLS 握手\r\n19:30:16.037  #1 +15001ms  失败 · TLS 握手或证书验证 · 等待超时",failed=1},true);
                        if(i==6)form.Session(new Reply{mode="host",info="PM2-（仅作界面预览，实际邀请由房主生成）",protocol="UDP",until="23:45",entry="[2001:db8::1]:12345",log="19:30:01.036  房主 · IPv6 TCP 12345 监听中 → 本机 UDP 7777 · 等待好友测试"},true);
                        form.Refresh();
                        using(var bmp=new Bitmap(form.Width,form.Height)){
                            form.DrawToBitmap(bmp,new Rectangle(0,0,form.Width,form.Height));
                            bmp.Save("dist/view"+i+".png",System.Drawing.Imaging.ImageFormat.Png);
                        }
                    }
                    fixture.Stop();
                    return;
                }
                Application.Run(form);
            }
        }catch(Exception e){
            if(args.Length>0){File.WriteAllText("dist/preview-error.txt",e.ToString());Environment.ExitCode=1;}
            else MessageBox.Show(e.Message,"PortMate 无法启动");
        }
    }
}
